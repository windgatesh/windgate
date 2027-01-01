package sso

import (
	"errors"
	"net"
	"net/url"
	"strings"
)

const (
	schemeHTTP  = "http"
	schemeHTTPS = "https"
	schemeMark  = "://"
	localhost   = "localhost"
)

var (
	ErrAddress  = errors.New("sso: that isn't a valid address")
	ErrInsecure = errors.New("sso: the address must use https")
)

func CleanAddress(raw string) (string, error) {
	raw = strings.TrimSpace(raw)

	if !strings.Contains(raw, schemeMark) {
		raw = schemeHTTPS + schemeMark + raw

		if parsed, err := url.Parse(raw); err == nil && isLoopback(parsed.Hostname()) {
			raw = schemeHTTP + strings.TrimPrefix(raw, schemeHTTPS)
		}
	}

	parsed, err := url.Parse(raw)

	if err != nil || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", ErrAddress
	}

	if parsed.Scheme != schemeHTTPS && (parsed.Scheme != schemeHTTP || !isLoopback(parsed.Hostname())) {
		return "", ErrInsecure
	}

	return strings.TrimRight(parsed.String(), "/"), nil
}

func HostOf(address string) string {
	parsed, err := url.Parse(address)

	if err != nil || parsed.Host == "" {
		return address
	}

	return parsed.Host
}

func isLoopback(host string) bool {
	address := net.ParseIP(host)
	return host == localhost || (address != nil && address.IsLoopback())
}
