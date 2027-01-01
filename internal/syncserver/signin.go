package syncserver

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"time"

	"github.com/windgatesh/windgate/internal/core/signin"
)

const (
	ClientID    = "windgate"

	ownName      = "Windgate account"
	responseCode = "code"
	methodS256   = "S256"
	codeLifetime = time.Minute
	maxCodes     = 10000
	maxForm      = 16 << 10
)

//go:embed login.html
var loginSource string

var loginPage = template.Must(template.New("login").Parse(loginSource))

type grant struct {
	account   string
	redirect  string
	challenge string
	nonce     string
	expires   time.Time
}

type loginView struct {
	Username string
	Problem  string
	Style    string
}

func (server *Server) showLogin(writer http.ResponseWriter, request *http.Request) {
	if !server.checkAuthorize(writer, request) {
		return
	}

	server.renderLogin(writer, http.StatusOK, loginView{})
}

func (server *Server) login(writer http.ResponseWriter, request *http.Request) {
	if !server.checkAuthorize(writer, request) {
		return
	}

	request.Body = http.MaxBytesReader(writer, request.Body, maxForm)
	username := request.PostFormValue("username")
	account, err := server.accounts.verify(request.Context(), username, request.PostFormValue("password"))

	if errors.Is(err, errWrongPassword) {
		server.renderLogin(writer, http.StatusUnauthorized, loginView{Username: username, Problem: "Wrong username or password"})
		return
	}

	if errors.Is(err, errTooMany) {
		server.renderLogin(writer, http.StatusTooManyRequests, loginView{Username: username, Problem: "Too many attempts. Wait half a minute"})
		return
	}

	if err != nil {
		server.fail(writer, "signin: verify", err)
		return
	}

	query := request.URL.Query()
	redirect := query.Get("redirect_uri")
	code := server.issueCode(grant{account: account.ID, redirect: redirect, challenge: query.Get("code_challenge"), nonce: query.Get("nonce")})
	target, _ := url.Parse(redirect)
	target.RawQuery = url.Values{"code": {code}, "state": {query.Get("state")}, "iss": {server.config.URL}}.Encode()
	writer.Header().Set(headerCache, noStore)
	http.Redirect(writer, request, target.String(), http.StatusSeeOther)
}

func (server *Server) checkAuthorize(writer http.ResponseWriter, request *http.Request) bool {
	query := request.URL.Query()
	challenge, err := base64.RawURLEncoding.DecodeString(query.Get("code_challenge"))

	valid := err == nil && len(challenge) == 32 &&
		query.Get("code_challenge_method") == methodS256 &&
		query.Get("client_id") == ClientID &&
		query.Get("response_type") == responseCode &&
		allowedRedirect(query.Get("redirect_uri"))

	if !valid {
		http.Error(writer, "This sign-in link isn't valid. Start again from Windgate.", http.StatusBadRequest)
	}

	return valid
}

func allowedRedirect(raw string) bool {
	if raw == signin.AppRedirect {
		return true
	}

	target, err := url.Parse(raw)
	return err == nil && target.Scheme == schemeHTTP && target.Hostname() == "127.0.0.1" && target.Path == "/" && target.RawQuery == "" && target.Fragment == "" && target.User == nil
}

func (server *Server) issueCode(issued grant) string {
	server.mu.Lock()
	defer server.mu.Unlock()

	now := server.now()

	for code, pending := range server.codes {
		if now.After(pending.expires) {
			delete(server.codes, code)
		}
	}

	if len(server.codes) >= maxCodes {
		clear(server.codes)
	}

	code := rand.Text()
	issued.expires = now.Add(codeLifetime)
	server.codes[code] = issued
	return code
}

func (server *Server) takeCode(code string) (grant, bool) {
	server.mu.Lock()
	defer server.mu.Unlock()

	issued, found := server.codes[code]
	delete(server.codes, code)
	return issued, found && !server.now().After(issued.expires)
}

func (server *Server) renderLogin(writer http.ResponseWriter, status int, view loginView) {
	view.Style = rand.Text()
	var page bytes.Buffer

	if err := loginPage.Execute(&page, view); err != nil {
		server.fail(writer, "signin: page", err)
		return
	}

	header := writer.Header()
	header.Set(headerContentType, typeHTML)
	header.Set(headerCache, noStore)
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", "default-src 'none'; style-src 'nonce-"+view.Style+"'; base-uri 'none'; frame-ancestors 'none'")
	writer.WriteHeader(status)
	writer.Write(page.Bytes())
}
