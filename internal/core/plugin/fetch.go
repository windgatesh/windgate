package plugin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
)

const (
	fetchTimeout = 20 * time.Second
	maxResponse  = 1 << 20
	maxRedirects = 5
	httpsPort    = "443"
	userAgent    = "Windgate-Plugin"
	agentHeader  = "User-Agent"
)

var (
	errSite      = errors.New("the plugin can only use https and the sites in its network list")
	errRedirects = errors.New("too many redirects")
	errResponse  = errors.New("the response is larger than 1 MB")
)

func (access Access) reaches(link *url.URL) bool {
	if link.Scheme != httpsScheme || link.User != nil || link.Port() != "" && link.Port() != httpsPort {
		return false
	}

	return slices.Contains(access.Network, strings.ToLower(link.Hostname()))
}

func (run *runtime) fetch(state *lua.LState) int {
	link := state.CheckString(1)
	options := state.OptTable(2, state.NewTable())
	method := strings.ToUpper(lua.LVAsString(options.RawGetString("method")))
	body := lua.LVAsString(options.RawGetString("body"))
	headers := http.Header{agentHeader: {userAgent}}

	if table, ok := options.RawGetString("headers").(*lua.LTable); ok {
		table.ForEach(func(key, value lua.LValue) { headers.Set(key.String(), value.String()) })
	}

	var status int
	var data []byte
	var err error
	run.outside(func() { status, data, err = run.request(method, link, body, headers) })

	if err != nil {
		return failed(state, err)
	}

	value := state.NewTable()
	value.RawSetString("status", lua.LNumber(status))
	value.RawSetString("body", lua.LString(data))
	state.Push(value)
	return 1
}

func (run *runtime) request(method, link, body string, headers http.Header) (int, []byte, error) {
	ctx, cancel := context.WithTimeout(run.ctx, fetchTimeout)
	defer cancel()

	if method == "" {
		method = http.MethodGet
	}

	request, err := http.NewRequestWithContext(ctx, method, link, strings.NewReader(body))

	if err != nil {
		return 0, nil, fmt.Errorf("plugin: request: %w", err)
	}

	if !run.granted.reaches(request.URL) {
		return 0, nil, errSite
	}

	request.Header = headers

	client := http.Client{CheckRedirect: func(next *http.Request, before []*http.Request) error {
		if len(before) >= maxRedirects {
			return errRedirects
		}

		if !run.granted.reaches(next.URL) {
			return errSite
		}

		return nil
	}}

	response, err := client.Do(request)

	if err != nil {
		return 0, nil, fmt.Errorf("plugin: request: %w", err)
	}

	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponse+1))

	if err != nil {
		return 0, nil, fmt.Errorf("plugin: read response: %w", err)
	}

	if len(data) > maxResponse {
		return 0, nil, errResponse
	}

	return response.StatusCode, data, nil
}
