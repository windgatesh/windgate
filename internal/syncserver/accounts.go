package syncserver

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"

	"github.com/windgatesh/windgate/internal/syncserver/db/gen"
)

const (
	MinPassword = 10

	maxUsername = 64
	maxPassword = 1024
	saltSize    = 16
	hashSize    = 32
	hashTime    = 3
	hashMemory  = 64 * 1024
	hashThreads = 1
	hashSlots   = 2

	freeAttempts = 5
	maxWait      = 30 * time.Second
	forgetAfter  = 15 * time.Minute
	maxAttempts  = 4096
)

var (
	ErrAccountExists = errors.New("that username is taken")
	ErrNoAccount     = errors.New("there is no account with that username")
	ErrUsername      = errors.New("use 1 to 64 characters for the username, without spaces")
	ErrPassword      = fmt.Errorf("use at least %d characters for the password", MinPassword)

	errWrongPassword = errors.New("wrong username or password")
	errTooMany       = errors.New("too many attempts")
)

type attempts struct {
	failed int
	last   time.Time
}

type Accounts struct {
	queries *gen.Queries
	issuer  string
	now     func() time.Time
	hashing chan struct{}
	mu      sync.Mutex
	failed  map[string]attempts
}

func NewAccounts(pool *sql.DB, issuer string) *Accounts {
	return &Accounts{queries: gen.New(pool), issuer: issuer, now: time.Now, hashing: make(chan struct{}, hashSlots), failed: map[string]attempts{}}
}

func (accounts *Accounts) Add(ctx context.Context, username, password string) error {
	if err := checkUsername(username); err != nil {
		return err
	}

	if err := checkPassword(password); err != nil {
		return err
	}

	_, err := accounts.queries.AccountByName(ctx, username)

	if err == nil {
		return ErrAccountExists
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("accounts: find: %w", err)
	}

	salt := randomBytes(saltSize)

	return accounts.queries.CreateAccount(ctx, gen.CreateAccountParams{
		ID:       rand.Text(),
		Username: username,
		Salt:     salt,
		Password: accounts.hash(password, salt),
		Created:  accounts.now().Unix(),
	})
}

func (accounts *Accounts) ChangePassword(ctx context.Context, username, password string) error {
	if err := checkPassword(password); err != nil {
		return err
	}

	account, err := accounts.find(ctx, username)

	if err != nil {
		return err
	}

	salt := randomBytes(saltSize)
	err = accounts.queries.SetPassword(ctx, gen.SetPasswordParams{ID: account.ID, Salt: salt, Password: accounts.hash(password, salt)})

	if err != nil {
		return fmt.Errorf("accounts: password: %w", err)
	}

	return accounts.queries.DeleteAccountSessions(ctx, account.ID)
}

func (accounts *Accounts) Remove(ctx context.Context, username string) error {
	account, err := accounts.find(ctx, username)

	if err != nil {
		return err
	}

	if err := accounts.queries.DeleteAccount(ctx, account.ID); err != nil {
		return fmt.Errorf("accounts: remove: %w", err)
	}

	return accounts.queries.DeleteVault(ctx, gen.DeleteVaultParams{Issuer: accounts.issuer, Subject: account.ID})
}

func (accounts *Accounts) List(ctx context.Context) ([]string, error) {
	rows, err := accounts.queries.ListAccounts(ctx)

	if err != nil {
		return nil, fmt.Errorf("accounts: list: %w", err)
	}

	names := make([]string, len(rows))

	for index, row := range rows {
		names[index] = row.Username
	}

	return names, nil
}

func (accounts *Accounts) find(ctx context.Context, username string) (gen.Account, error) {
	account, err := accounts.queries.AccountByName(ctx, username)

	if errors.Is(err, sql.ErrNoRows) {
		return gen.Account{}, ErrNoAccount
	}

	if err != nil {
		return gen.Account{}, fmt.Errorf("accounts: find: %w", err)
	}

	return account, nil
}

func (accounts *Accounts) verify(ctx context.Context, username, password string) (gen.Account, error) {
	if len(username) > maxUsername || len(password) > maxPassword {
		return gen.Account{}, errWrongPassword
	}

	if !accounts.allowed(username) {
		return gen.Account{}, errTooMany
	}

	account, err := accounts.queries.AccountByName(ctx, username)
	known := err == nil

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return gen.Account{}, fmt.Errorf("accounts: find: %w", err)
	}

	if !known {
		account.Salt, account.Password = make([]byte, saltSize), make([]byte, hashSize)
	}

	matches := subtle.ConstantTimeCompare(accounts.hash(password, account.Salt), account.Password) == 1

	if !matches || !known {
		accounts.recordFailure(username)
		return gen.Account{}, errWrongPassword
	}

	accounts.forget(username)
	return account, nil
}

func (accounts *Accounts) hash(password string, salt []byte) []byte {
	accounts.hashing <- struct{}{}
	defer func() { <-accounts.hashing }()

	return argon2.IDKey([]byte(password), salt, hashTime, hashMemory, hashThreads, hashSize)
}

func (accounts *Accounts) allowed(username string) bool {
	accounts.mu.Lock()
	defer accounts.mu.Unlock()

	tried := accounts.failed[strings.ToLower(username)]

	if tried.failed < freeAttempts {
		return true
	}

	wait := min(time.Second<<min(tried.failed-freeAttempts, 10), maxWait)
	return accounts.now().Sub(tried.last) >= wait
}

func (accounts *Accounts) recordFailure(username string) {
	accounts.mu.Lock()
	defer accounts.mu.Unlock()

	now := accounts.now()

	for name, tried := range accounts.failed {
		if now.Sub(tried.last) > forgetAfter {
			delete(accounts.failed, name)
		}
	}

	if len(accounts.failed) >= maxAttempts {
		clear(accounts.failed)
	}

	name := strings.ToLower(username)
	accounts.failed[name] = attempts{failed: accounts.failed[name].failed + 1, last: now}
}

func (accounts *Accounts) forget(username string) {
	accounts.mu.Lock()
	defer accounts.mu.Unlock()

	delete(accounts.failed, strings.ToLower(username))
}

func checkUsername(username string) error {
	if username == "" || len(username) > maxUsername || strings.ContainsFunc(username, isBlank) {
		return ErrUsername
	}

	return nil
}

func isBlank(char rune) bool {
	return char <= ' ' || char == 0x7f
}

func checkPassword(password string) error {
	if len([]rune(password)) < MinPassword || len(password) > maxPassword {
		return ErrPassword
	}

	return nil
}

func randomBytes(count int) []byte {
	data := make([]byte, count)
	rand.Read(data)
	return data
}
