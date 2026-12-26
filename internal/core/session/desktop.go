package session

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/windgatesh/windgate/internal/core/rdpx"
	"github.com/windgatesh/windgate/internal/core/sshx"
	"github.com/windgatesh/windgate/internal/core/vault"
)

const (
	DesktopCertificate = "Remote Desktop certificate"

	desktopHostPrefix = "rdp://"
	defaultWidth      = 1280
	defaultHeight     = 800
)

type desktop struct {
	conn *rdpx.Conn
	jump *sshx.Client
}

type desktopView struct {
	size  image.Point
	scale int
}

func (desktop *desktop) close() {
	if desktop == nil {
		return
	}

	desktop.conn.Close()
	closeJump(desktop.jump)
}

func closeJump(jump *sshx.Client) {
	if jump != nil {
		jump.Close()
	}
}

func (session *Session) Desktop() *rdpx.Conn {
	session.mu.Lock()
	defer session.mu.Unlock()

	if session.desktop == nil {
		return nil
	}

	return session.desktop.conn
}

func (session *Session) ResizeDesktop(size image.Point, scale int) {
	session.mu.Lock()
	session.view = desktopView{size: size, scale: scale}
	desktop := session.desktop
	session.mu.Unlock()

	if desktop != nil {
		desktop.conn.Resize(size)
	}

	session.sizedOnce.Do(func() { close(session.sized) })
}

func (session *Session) connectDesktop(gen int) {
	opened, err := session.dialDesktop()

	if err != nil {
		session.fail(gen, err)
		return
	}

	session.mu.Lock()

	select {
	case <-session.done:
		session.mu.Unlock()
		opened.close()
		return
	default:
	}

	session.desktop = opened
	session.state = Connected
	session.started = time.Now()
	size := session.view.size
	session.mu.Unlock()

	if size != (image.Point{}) {
		opened.conn.Resize(size)
	}

	session.opts.OnChange()
	err = opened.conn.Run()

	if errors.Is(err, net.ErrClosed) {
		err = io.EOF
	}

	session.closed(gen, err)
}

func (session *Session) dialDesktop() (*desktop, error) {
	hooks := session.startSteps()
	ctx, cancel := session.untilDone()
	defer cancel()

	target := session.opts.Target
	host := target.Host
	address := net.JoinHostPort(host.Address, strconv.Itoa(host.EffectivePort()))
	dial := rdpx.DialTCP
	var jump *sshx.Client

	if target.Jump != nil {
		hooks.Progress(fmt.Sprintf("Connecting to jump host %s…", target.Jump.Host.Title()))
		client, err := sshx.Dial(ctx, *target.Jump, session.opts.Vault, hooks, session.opts.KeepAlive)

		if err != nil {
			return nil, fmt.Errorf("jump host %s: %w", target.Jump.Host.Title(), err)
		}

		jump = client
		dial = func(ctx context.Context, address string) (net.Conn, error) {
			return client.DialContext(ctx, "tcp", address)
		}
	}

	conn, err := session.openDesktop(ctx, address, dial, hooks)

	if err != nil {
		closeJump(jump)
		return nil, err
	}

	session.step("Connected", false)
	return &desktop{conn: conn, jump: jump}, nil
}

func (session *Session) openDesktop(ctx context.Context, address string, dial rdpx.Dialer, hooks sshx.Hooks) (*rdpx.Conn, error) {
	host := session.opts.Target.Host
	hooks.Progress(fmt.Sprintf("Connecting to %s…", address))
	fingerprint, err := rdpx.Fingerprint(ctx, address, dial)

	if err != nil {
		return nil, err
	}

	hooks.Progress("Checking the server's identity…")

	if err := trustDesktop(session.opts.Vault, address, fingerprint, hooks.ConfirmHostKey); err != nil {
		return nil, err
	}

	domain, username := SplitDomain(host)
	password := host.Password

	if password == "" && hooks.AskPassword != nil {
		answer, ok := hooks.AskPassword(fmt.Sprintf("Password for %s on %s", username, host.Title()))

		if !ok || answer == "" {
			return nil, rdpx.ErrNoPassword
		}

		password = answer
	}

	session.mu.Lock()
	view := session.view
	session.mu.Unlock()

	if view.size == (image.Point{}) {
		view.size = image.Pt(defaultWidth, defaultHeight)
	}

	hooks.Progress("Signing in…")

	return rdpx.Dial(ctx, rdpx.Options{
		Address:     address,
		Domain:      domain,
		Username:    username,
		Password:    password,
		Fingerprint: fingerprint,
		Width:       view.size.X,
		Height:      view.size.Y,
		Scale:       view.scale,
		Layout:      session.opts.KeyboardLayout,
		Dial:        dial,
		OnFrame:     session.opts.OnOutput,
		OnClipboard: session.opts.OnDesktopCopy,
	})
}

func SplitDomain(host vault.Host) (domain, username string) {
	username = sshx.User(host)

	if host.Domain != "" {
		return host.Domain, username
	}

	if before, after, ok := strings.Cut(username, `\`); ok {
		return before, after
	}

	return "", username
}

func trustDesktop(store *vault.Vault, address, fingerprint string, confirm func(sshx.HostKeyInfo) bool) error {
	name := desktopHostPrefix + address
	known, ok := store.KnownHost(name)

	if ok && known.Key == fingerprint {
		return nil
	}

	info := sshx.HostKeyInfo{Host: address, KeyType: DesktopCertificate, Fingerprint: readable(fingerprint)}

	if ok {
		info.Changed, info.OldFingerprint = true, known.Fingerprint
	}

	if confirm == nil || !confirm(info) {
		return rdpx.ErrCertRejected
	}

	return store.TrustHost(vault.KnownHost{Host: name, KeyType: DesktopCertificate, Key: fingerprint, Fingerprint: info.Fingerprint})
}

func readable(fingerprint string) string {
	var pairs []string

	for index := 0; index+1 < len(fingerprint); index += 2 {
		pairs = append(pairs, fingerprint[index:index+2])
	}

	return "SHA256 " + strings.ToUpper(strings.Join(pairs, ":"))
}
