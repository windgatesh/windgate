package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/windgatesh/windgate/internal/syncserver"
)

var errMismatch = errors.New("the passwords don't match")

func manageUsers(ctx context.Context, accounts *syncserver.Accounts, args []string) error {
	if len(args) == 1 && args[0] == "list" {
		return listUsers(ctx, accounts)
	}

	if len(args) != 2 {
		return errUsage
	}

	action, name := args[0], args[1]

	switch action {
	case "add":
		return withPassword(func(password string) error { return accounts.Add(ctx, name, password) })
	case "password":
		return withPassword(func(password string) error { return accounts.ChangePassword(ctx, name, password) })
	case "remove":
		return accounts.Remove(ctx, name)
	}

	return errUsage
}

func listUsers(ctx context.Context, accounts *syncserver.Accounts) error {
	names, err := accounts.List(ctx)

	if err != nil {
		return err
	}

	for _, name := range names {
		fmt.Println(name)
	}

	return nil
}

func withPassword(use func(password string) error) error {
	password, err := readPassword()

	if err != nil {
		return err
	}

	return use(password)
}

func readPassword() (string, error) {
	input := int(os.Stdin.Fd())

	if !term.IsTerminal(input) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')

		if line == "" && err != nil {
			return "", fmt.Errorf("password: %w", err)
		}

		return strings.TrimRight(line, "\r\n"), nil
	}

	first, err := ask(input, "Password: ")

	if err != nil {
		return "", err
	}

	second, err := ask(input, "Again: ")

	if err != nil {
		return "", err
	}

	if first != second {
		return "", errMismatch
	}

	return first, nil
}

func ask(input int, question string) (string, error) {
	fmt.Fprint(os.Stderr, question)
	typed, err := term.ReadPassword(input)
	fmt.Fprintln(os.Stderr)

	if err != nil {
		return "", fmt.Errorf("password: %w", err)
	}

	return string(typed), nil
}
