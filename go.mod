module github.com/windgatesh/windgate

go 1.26.12

require (
	gioui.org v0.10.3
	gioui.org/x v0.10.3
	github.com/go-text/typesetting v0.3.5
	github.com/godbus/dbus/v5 v5.2.4
	github.com/pkg/sftp v1.13.13
	github.com/rivo/uniseg v0.4.7 // indirect
	golang.org/x/crypto v0.62.0
	golang.org/x/exp/shiny v0.0.0-20260908205506-85c1c2202aba // indirect
	golang.org/x/image v0.49.0
	golang.org/x/sys v0.51.0
)

require (
	gioui.org/shader v1.0.9 // indirect
	git.wow.st/gmp/jni v0.0.0-20210610011705-34026c7e22d0 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/go-jose/go-jose/v4 v4.1.9 // indirect
	github.com/go-ole/go-ole v1.2.6 // indirect
	github.com/google/jsonschema-go v0.4.3 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/kr/fs v0.1.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/segmentio/asm v1.1.3 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	golang.org/x/exp v0.0.0-20250408133849-7e4ce0ab07d0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
	modernc.org/sqlite v1.64.0 // indirect
	rsc.io/qr v0.2.0 // indirect
)

require (
	github.com/coreos/go-oidc/v3 v3.22.0
	github.com/modelcontextprotocol/go-sdk v1.9.1
	github.com/windgatesh/glyphs v0.0.0
	github.com/windgatesh/pty v0.0.0
	github.com/windgatesh/server v0.0.0-20270101225603-7b6e20b79df8
	github.com/windgatesh/tlpconv v0.1.1
	github.com/windgatesh/vt v0.0.0
	github.com/yuin/goldmark v1.8.8
	github.com/yuin/gopher-lua v1.1.2
	golang.org/x/oauth2 v0.36.0
	gopkg.in/yaml.v3 v3.0.1
)

// The libraries live in libs/ until they are published under github.com/windgatesh.
replace (
	gioui.org => ./libs/gio
	github.com/windgatesh/glyphs => ./libs/glyphs
	github.com/windgatesh/pty => ./libs/pty
	github.com/windgatesh/vt => ./libs/vt
)
