package rdpx

import (
	"errors"
	"strconv"
	"strings"

	"github.com/casvisor/gordp/x224"

	"github.com/windgatesh/windgate/internal/core/sshx"
)

var (
	ErrCertRejected = errors.New("server certificate rejected")
	ErrNoPassword   = errors.New("no password was entered")
	errBroken       = errors.New("the server sent data Windgate couldn't read")
)

func Explain(err error, port int) (title, hint string) {
	if err == nil {
		return sshx.Explain(err, port)
	}

	msg := strings.ToLower(err.Error())
	has := func(parts ...string) bool {
		for _, part := range parts {
			if strings.Contains(msg, part) {
				return true
			}
		}

		return false
	}

	switch {
	case errors.Is(err, ErrCertRejected):
		return "Server certificate rejected", "The server's identity wasn't trusted, so Windgate didn't connect."
	case errors.Is(err, ErrNoPassword):
		return "Password needed", "Remote Desktop needs a password to sign in."
	case errors.Is(err, x224.ErrStandardRDPSecurity):
		return "The server's encryption is too old", "It only offers legacy RDP security. Turn on TLS or Network Level Authentication on the server."
	case has("does not match pinned"):
		return "The server certificate changed", "It changed between the check and the sign-in, so Windgate didn't send the password. Try again."
	case sshx.Refused(err) || has("connection refused"):
		return "Connection refused", "Nothing is accepting connections on port " + strconv.Itoa(port) + ". Is Remote Desktop turned on there?"
	case has("password expired", "password must change", "0xc0000071", "0xc0000224"):
		return "The password has expired", "Change it on the server, then update it here."
	case has("0xc0000234", "locked out"):
		return "The account is locked", "Too many failed sign-ins. Wait or ask an administrator to unlock it."
	case has("server reported error", "authentication likely failed", "logon failure"):
		return "Sign-in failed", "The server refused the credentials. Check the username, password and domain."
	case strings.HasPrefix(msg, "nla:") && (sshx.Dropped(err) || has("eof", "reset by peer", "forcibly closed")):
		return "Sign-in failed", "The server closed the connection while signing in. Check the username, password and domain."
	case has("tls handshake"):
		return "Couldn't secure the connection", "The server doesn't support TLS 1.2, which Windgate needs."
	}

	return sshx.Explain(err, port)
}
