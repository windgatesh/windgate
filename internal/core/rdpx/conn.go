package rdpx

import (
	"context"
	"errors"
	"fmt"
	"image"
	"net"
	"sync"
	"time"

	"github.com/casvisor/gordp"
	"github.com/casvisor/gordp/bitmap"
)

const (
	connectTimeout = 30 * time.Second
	pumpWait       = 30 * time.Millisecond
	taskQueue      = 64
	inputQueue     = 1024
	pasteWait      = 400 * time.Millisecond
	defaultScale   = 100
	minSide        = 200
)

type Options struct {
	Address     string
	Domain      string
	Username    string
	Password    string
	Fingerprint string
	Width       int
	Height      int
	Scale       int
	Layout      uint32
	Dial        Dialer
	OnFrame     func()
	OnClipboard func(text string) bool
}

type Conn struct {
	Screen *Screen

	client  *gordp.Client
	options Options
	tasks   chan func()
	input   chan func() error
	done    chan struct{}
	once    sync.Once

	wanted  image.Point
	asked   image.Point
	offered func()

	mu      sync.Mutex
	pointer *gordp.Pointer
	shared  shared
}

func Dial(ctx context.Context, options Options) (*Conn, error) {
	if options.Fingerprint == "" {
		return nil, ErrCertRejected
	}

	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	size := FitSize(image.Pt(options.Width, options.Height))
	conn := &Conn{
		Screen:  newScreen(size.X, size.Y),
		options: options,
		tasks:   make(chan func(), taskQueue),
		input:   make(chan func() error, inputQueue),
		done:    make(chan struct{}),
		asked:   size,
		wanted:  size,
	}

	var opened net.Conn
	release := func() bool { return true }
	dial := func(_, address string) (net.Conn, error) {
		raw, err := options.Dial(ctx, address)

		if err == nil {
			opened = raw
			release = context.AfterFunc(ctx, func() { raw.Close() })
		}

		return raw, err
	}

	conn.client = gordp.NewClient(options.Address, options.Domain, options.Username, options.Password,
		gordp.WithTimeout(handshakeTimeout),
		gordp.WithServerCertFingerprint(options.Fingerprint),
		gordp.WithDialer(dial),
		gordp.WithDesktopSize(uint16(size.X), uint16(size.Y)),
		gordp.WithScaleFactor(max(options.Scale, defaultScale)),
		gordp.WithKeyboardLayout(options.Layout),
		gordp.WithGFX(newSurfaces(conn.Screen, options.OnFrame), gordp.GFXOptions{}),
	)
	conn.client.OnBitmap = conn.drawBitmaps
	conn.client.OnPointer = conn.setPointer
	conn.client.OnClipboard = conn.remoteCopied
	conn.client.OnClipboardOffered = conn.clipboardOffered

	if err := guard(conn.client.Connect); err != nil {
		if opened != nil {
			opened.Close()
		}

		return nil, errors.Join(ctx.Err(), err)
	}

	if !release() {
		conn.client.Close()
		return nil, ctx.Err()
	}

	go conn.sendInput()
	return conn, nil
}

func guard(run func() error) (err error) {
	defer func() {
		if recover() != nil {
			err = errBroken
		}
	}()

	return run()
}

func FitSize(size image.Point) image.Point {
	return image.Pt(min(max(size.X, minSide), maxSide)&^1, min(max(size.Y, minSide), maxSide))
}

func (conn *Conn) Run() error {
	defer conn.Close()

	return guard(func() error {
		for {
			if _, err := conn.client.PumpFrame(pumpWait); err != nil {
				return fmt.Errorf("rdp: %w", err)
			}

			if !conn.client.GFXActive() {
				conn.Screen.resize(conn.client.DesktopSize())
			}

			if err := conn.runTasks(); err != nil {
				return err
			}

			conn.applySize()
		}
	})
}

func (conn *Conn) runTasks() error {
	for {
		select {
		case <-conn.done:
			return net.ErrClosed
		case task := <-conn.tasks:
			task()
		default:
			return nil
		}
	}
}

func (conn *Conn) applySize() {
	if conn.wanted == conn.asked {
		return
	}

	if conn.client.Resize(uint16(conn.wanted.X), uint16(conn.wanted.Y)) == nil {
		conn.asked = conn.wanted
	}
}

func (conn *Conn) Resize(size image.Point) {
	size = FitSize(size)
	conn.schedule(func() { conn.wanted = size })
}

func (conn *Conn) schedule(task func()) {
	select {
	case conn.tasks <- task:
	case <-conn.done:
	default:
	}
}

func (conn *Conn) Close() error {
	conn.once.Do(func() {
		close(conn.done)
		conn.client.Close()
	})

	return nil
}

func (conn *Conn) drawBitmaps(areas []bitmap.Rect) {
	conn.Screen.resize(conn.client.DesktopSize())

	for _, area := range areas {
		at := image.Pt(area.DestLeft, area.DestTop)
		conn.Screen.draw(image.Rectangle{Min: at, Max: at.Add(image.Pt(area.Width, area.Height))}, area.RGBA)
	}

	conn.options.OnFrame()
}

func (conn *Conn) setPointer(pointer *gordp.Pointer) {
	conn.mu.Lock()
	conn.pointer = pointer
	conn.mu.Unlock()
	conn.options.OnFrame()
}

func (conn *Conn) Pointer() *gordp.Pointer {
	conn.mu.Lock()
	defer conn.mu.Unlock()

	return conn.pointer
}
