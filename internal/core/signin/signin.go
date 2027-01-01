package signin

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
)

const (
	loopbackAddress = "127.0.0.1:0"
	doneTitle       = "Signed in to Windgate"
	doneDetail      = "You can close this tab and go back to Windgate."
	failedTitle     = "Windgate couldn't sign you in"
	failedDetail    = "Close this tab and try again from Windgate."
	answerPage      = `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>%s</title><body style="margin:0;height:100vh;display:grid;place-items:center;background:#0b0b0b;color:#eaeaea;font:15px system-ui,sans-serif"><div style="text-align:center"><h1 style="font-size:20px;font-weight:600;margin:0 0 8px">%s</h1><p style="color:#8a8a8a;margin:0">%s</p></div>`
)

var ErrDenied = errors.New("signin: sign-in was cancelled")

type Receiver interface {
	Address() string
	Wait(ctx context.Context) (url.Values, error)
	Close() error
}

type Browser struct {
	Open   func(link string)
	Listen func(state string) (Receiver, error)
}

type loopback struct {
	listener net.Listener
	server   *http.Server
	answers  chan url.Values
}

func NewState() string {
	return rand.Text()
}

func Loopback(state string) (Receiver, error) {
	listener, err := net.Listen("tcp", loopbackAddress)

	if err != nil {
		return nil, fmt.Errorf("signin: listen: %w", err)
	}

	receiver := &loopback{listener: listener, answers: make(chan url.Values, 1)}
	receiver.server = &http.Server{Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		answer := request.URL.Query()

		if !Matches(answer, state) {
			http.NotFound(writer, request)
			return
		}

		title, detail := doneTitle, doneDetail

		if answer.Get("code") == "" {
			title, detail = failedTitle, failedDetail
		}

		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(writer, answerPage, title, title, detail)

		select {
		case receiver.answers <- answer:
		default:
		}
	})}

	go receiver.server.Serve(listener)
	return receiver, nil
}

func (loopback *loopback) Address() string {
	return "http://" + loopback.listener.Addr().String() + "/"
}

func (loopback *loopback) Wait(ctx context.Context) (url.Values, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case answer := <-loopback.answers:
		return answer, nil
	}
}

func (loopback *loopback) Close() error {
	return loopback.server.Shutdown(context.Background())
}

func Matches(answer url.Values, state string) bool {
	return subtle.ConstantTimeCompare([]byte(answer.Get("state")), []byte(state)) == 1
}

func Code(answer url.Values) (string, error) {
	if answer.Get("error") != "" || answer.Get("code") == "" {
		return "", ErrDenied
	}

	return answer.Get("code"), nil
}
