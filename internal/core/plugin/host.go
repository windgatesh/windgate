package plugin

import (
	"context"
	"errors"
	"regexp"
)

const (
	EventConnect    = "connect"
	EventDisconnect = "disconnect"
	EventOutput     = "output"

	KindSSH   = "ssh"
	KindLocal = "local"

	NoticeInfo    = "info"
	NoticeSuccess = "success"
	NoticeError   = "error"
)

var (
	ErrLocked    = errors.New("Windgate is locked")
	ErrNoSession = errors.New("the session is closed or isn't connected")
	ErrNoHost    = errors.New("there is no such host")
	ErrNoTheme   = errors.New("there is no such theme")
)

type Session struct {
	ID      string
	Kind    string
	State   string
	Active  bool
	Title   string
	Address string
	User    string
	Port    int
	HostID  string
}

type SavedHost struct {
	ID      string
	Label   string
	Address string
	User    string
	Port    int
	Folder  string
	Tags    []string
}

type RunResult struct {
	Code   int
	Output string
	Errors string
}

type Host interface {
	Locked() bool
	Version() string
	Sessions() []Session
	Hosts() []SavedHost
	Send(sessionID, text string) error
	Run(ctx context.Context, sessionID, command string) (RunResult, error)
	Connect(hostID string) error
	Theme() string
	SetTheme(name string) error
	Notify(from, kind, title, message string)
	Copy(text string)
}

type Event struct {
	Name    string
	Session Session
	Line    string
}

type Command struct {
	Plugin   string
	Title    string
	Detail   string
	Shortcut string
	Menu     bool
	run      func(session *Session, selection string)
}

func (command Command) Run(session *Session, selection string) {
	command.run(session, selection)
}

type Status struct {
	Plugin string
	Text   string
}

type Highlight struct {
	Pattern *regexp.Regexp
	Color   string
}
