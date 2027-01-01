package syncserver

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/windgatesh/windgate/internal/syncserver/db"
)

const (
	testAddress  = "http://127.0.0.1:8080"
	testRedirect = "http://127.0.0.1:50000/"
	testPassword = "correct horse battery"
	testVerifier = "a-verifier-long-enough-to-be-used-in-the-tests"
)

type bench struct {
	t       *testing.T
	handler http.Handler
	now     time.Time
}

func newBench(t *testing.T) *bench {
	t.Helper()

	pool, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "sync.db"))

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { pool.Close() })
	bench := &bench{t: t, now: time.Now()}
	server, err := New(t.Context(), Options{
		Config: Config{URL: testAddress, Accounts: true, TokenLifetime: defaultTokenLifetime},
		Pool:   pool,
		Log:    slog.New(slog.DiscardHandler),
		Now:    func() time.Time { return bench.now },
	})

	if err != nil {
		t.Fatal(err)
	}

	if err := server.accounts.Add(t.Context(), "ana", testPassword); err != nil {
		t.Fatal(err)
	}

	bench.handler = server.Handler()
	return bench
}

func (bench *bench) send(method, target, body string, headers ...string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, strings.NewReader(body))

	for index := 0; index < len(headers); index += 2 {
		request.Header.Set(headers[index], headers[index+1])
	}

	recorder := httptest.NewRecorder()
	bench.handler.ServeHTTP(recorder, request)
	return recorder
}

func (bench *bench) form(target string, values url.Values) *httptest.ResponseRecorder {
	return bench.send(http.MethodPost, target, values.Encode(), headerContentType, "application/x-www-form-urlencoded")
}

func authorizeLink(change func(query url.Values)) string {
	sum := sha256.Sum256([]byte(testVerifier))
	query := url.Values{
		"client_id": {ClientID}, "response_type": {responseCode}, "redirect_uri": {testRedirect}, "state": {"state"},
		"code_challenge_method": {methodS256}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
	}

	if change != nil {
		change(query)
	}

	return pathAuthorize + "?" + query.Encode()
}

func (bench *bench) code() string {
	bench.t.Helper()
	answer := bench.form(authorizeLink(nil), url.Values{"username": {"ana"}, "password": {testPassword}})
	target, err := url.Parse(answer.Header().Get("Location"))

	if err != nil || answer.Code != http.StatusSeeOther || target.Query().Get("code") == "" {
		bench.t.Fatalf("got %d to %q, want a code", answer.Code, target)
	}

	return target.Query().Get("code")
}

func (bench *bench) exchange(code, verifier string) *httptest.ResponseRecorder {
	return bench.form(pathToken, url.Values{"client_id": {ClientID}, "grant_type": {grantCode}, "code": {code}, "redirect_uri": {testRedirect}, "code_verifier": {verifier}})
}

func (bench *bench) renew(refresh string) *httptest.ResponseRecorder {
	return bench.form(pathToken, url.Values{"client_id": {ClientID}, "grant_type": {grantRefresh}, "refresh_token": {refresh}})
}

func (bench *bench) tokens(answer *httptest.ResponseRecorder) tokenResponse {
	bench.t.Helper()
	var tokens tokenResponse

	if answer.Code != http.StatusOK {
		bench.t.Fatalf("got %d: %s", answer.Code, answer.Body)
	}

	if err := json.Unmarshal(answer.Body.Bytes(), &tokens); err != nil {
		bench.t.Fatal(err)
	}

	return tokens
}

func TestAuthorizeRefusesUnsafeLinks(t *testing.T) {
	bench := newBench(t)

	for name, value := range map[string][2]string{
		"another site":     {"redirect_uri", "https://evil.example/"},
		"lookalike":        {"redirect_uri", "http://127.0.0.1.evil.example/"},
		"user in redirect": {"redirect_uri", "http://127.0.0.1:1@evil.example/"},
		"no challenge":     {"code_challenge", ""},
		"plain challenge":  {"code_challenge_method", "plain"},
		"another client":   {"client_id", "other"},
	} {
		link := authorizeLink(func(query url.Values) { query.Set(value[0], value[1]) })

		if answer := bench.send(http.MethodGet, link, ""); answer.Code != http.StatusBadRequest {
			t.Errorf("%s: got %d, want 400", name, answer.Code)
		}
	}

	if answer := bench.send(http.MethodGet, authorizeLink(nil), ""); answer.Code != http.StatusOK {
		t.Errorf("got %d for a good link, want 200", answer.Code)
	}
}

func TestCodesWorkOnceWithTheirVerifier(t *testing.T) {
	bench := newBench(t)

	if answer := bench.exchange(bench.code(), "another verifier"); answer.Code != http.StatusBadRequest {
		t.Fatalf("got %d with a wrong verifier, want 400", answer.Code)
	}

	code := bench.code()
	bench.tokens(bench.exchange(code, testVerifier))

	if answer := bench.exchange(code, testVerifier); answer.Code != http.StatusBadRequest {
		t.Fatalf("got %d for a used code, want 400", answer.Code)
	}

	late := bench.code()
	bench.now = bench.now.Add(2 * codeLifetime)

	if answer := bench.exchange(late, testVerifier); answer.Code != http.StatusBadRequest {
		t.Fatalf("got %d for an old code, want 400", answer.Code)
	}
}

func TestStolenRefreshTokenClosesTheSession(t *testing.T) {
	bench := newBench(t)
	first := bench.tokens(bench.exchange(bench.code(), testVerifier)).RefreshToken
	bench.tokens(bench.renew(first))
	second := bench.tokens(bench.renew(first)).RefreshToken
	third := bench.tokens(bench.renew(second)).RefreshToken

	if answer := bench.renew(first); answer.Code != http.StatusBadRequest {
		t.Fatalf("got %d for an old refresh token, want 400", answer.Code)
	}

	if answer := bench.renew(third); answer.Code != http.StatusBadRequest {
		t.Fatalf("got %d after a reuse, want the session closed", answer.Code)
	}
}

func TestVaultNeedsAValidToken(t *testing.T) {
	bench := newBench(t)
	tokens := bench.tokens(bench.exchange(bench.code(), testVerifier))
	parts := strings.Split(tokens.IDToken, ".")
	claims, err := base64.RawURLEncoding.DecodeString(parts[1])

	if err != nil {
		t.Fatal(err)
	}

	forged := base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(claims), `"name":"ana"`, `"name":"eve"`, 1)))
	unsigned := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`)) + "." + parts[1] + "."

	for name, token := range map[string]string{"none": "", "changed": parts[0] + "." + forged + "." + parts[2], "unsigned": unsigned, "refresh": tokens.RefreshToken} {
		if answer := bench.send(http.MethodGet, pathVault, "", "Authorization", bearerPrefix+token); answer.Code != http.StatusUnauthorized {
			t.Errorf("%s: got %d, want 401", name, answer.Code)
		}
	}

	if answer := bench.send(http.MethodGet, pathVault, "", "Authorization", bearerPrefix+tokens.IDToken); answer.Code != http.StatusNotFound {
		t.Errorf("got %d with a good token, want 404 before the first sync", answer.Code)
	}

	bench.now = bench.now.Add(defaultTokenLifetime + time.Second)

	if answer := bench.send(http.MethodGet, pathVault, "", "Authorization", bearerPrefix+tokens.IDToken); answer.Code != http.StatusUnauthorized {
		t.Errorf("got %d with an expired token, want 401", answer.Code)
	}
}

func TestVaultRefusesToOverwriteANewerVersion(t *testing.T) {
	bench := newBench(t)
	bearer := bearerPrefix + bench.tokens(bench.exchange(bench.code(), testVerifier)).IDToken
	put := func(sealed string, condition ...string) *httptest.ResponseRecorder {
		return bench.send(http.MethodPut, pathVault, sealed, append([]string{"Authorization", bearer}, condition...)...)
	}

	if answer := put("one"); answer.Code != http.StatusPreconditionRequired {
		t.Fatalf("got %d without a condition, want 428", answer.Code)
	}

	first := put("one", headerNoMatch, anyVersion)

	if first.Code != http.StatusNoContent {
		t.Fatalf("got %d, want 204", first.Code)
	}

	if answer := put("other", headerNoMatch, anyVersion); answer.Code != http.StatusPreconditionFailed {
		t.Fatalf("got %d creating twice, want 412", answer.Code)
	}

	version := first.Header().Get(headerETag)

	if answer := put("two", headerMatch, version); answer.Code != http.StatusNoContent {
		t.Fatalf("got %d, want 204", answer.Code)
	}

	if answer := put("three", headerMatch, version); answer.Code != http.StatusPreconditionFailed {
		t.Fatalf("got %d over a newer version, want 412", answer.Code)
	}

	saved, _ := io.ReadAll(bench.send(http.MethodGet, pathVault, "", "Authorization", bearer).Body)

	if string(saved) != "two" {
		t.Fatalf("got %q saved, want two", saved)
	}
}

func TestGuessingPasswordsSlowsDown(t *testing.T) {
	bench := newBench(t)
	try := func(password string) int {
		return bench.form(authorizeLink(nil), url.Values{"username": {"ana"}, "password": {password}}).Code
	}

	for range freeAttempts + 1 {
		try("wrong")
		bench.now = bench.now.Add(time.Second)
	}

	if got := try(testPassword); got != http.StatusTooManyRequests {
		t.Fatalf("got %d, want 429", got)
	}

	bench.now = bench.now.Add(maxWait)

	if got := try(testPassword); got != http.StatusSeeOther {
		t.Fatalf("got %d after waiting, want the sign-in to work", got)
	}
}

func TestConfigNeedsSafeAddresses(t *testing.T) {
	cases := map[string]struct {
		env map[string]string
		ok  bool
	}{
		"https":           {map[string]string{envURL: "https://sync.example.com/"}, true},
		"local":           {map[string]string{envURL: "http://localhost:8080"}, true},
		"plain http":      {map[string]string{envURL: "http://sync.example.com"}, false},
		"missing":         {nil, false},
		"path":            {map[string]string{envURL: "https://example.com/sync"}, false},
		"no client":       {map[string]string{envURL: "https://a.example", envIssuer: "https://id.example"}, false},
		"provider":        {map[string]string{envURL: "https://a.example", envIssuer: "https://id.example", envClientID: "windgate", envAccounts: "false"}, true},
		"nothing to use":  {map[string]string{envURL: "https://a.example", envAccounts: "false"}, false},
		"insecure issuer": {map[string]string{envURL: "https://a.example", envIssuer: "http://id.example", envClientID: "windgate"}, false},
	}

	for name, test := range cases {
		if _, err := LoadConfig(func(key string) string { return test.env[key] }); (err == nil) != test.ok {
			t.Errorf("%s: got %v, want ok=%v", name, err, test.ok)
		}
	}
}
