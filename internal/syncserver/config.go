package syncserver

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	envURL           = "WINDGATE_SYNC_URL"
	envListen        = "WINDGATE_SYNC_LISTEN"
	envData          = "WINDGATE_SYNC_DATA"
	envAccounts      = "WINDGATE_SYNC_ACCOUNTS"
	envName          = "WINDGATE_SYNC_OIDC_NAME"
	envIssuer        = "WINDGATE_SYNC_OIDC_ISSUER"
	envClientID      = "WINDGATE_SYNC_OIDC_CLIENT_ID"
	envTokenLifetime = "WINDGATE_SYNC_TOKEN_LIFETIME"

	defaultListen        = ":8080"
	defaultData          = "data"
	defaultName          = "SSO"
	defaultTokenLifetime = 10 * time.Minute

	schemeHTTP  = "http"
	schemeHTTPS = "https"
)

var errNoSignIn = errors.New("config: turn on " + envAccounts + " or set " + envIssuer)

type Provider struct {
	Name     string `json:"name"`
	Issuer   string `json:"issuer"`
	ClientID string `json:"clientId"`
}

type Config struct {
	URL           string
	Listen        string
	Data          string
	Accounts      bool
	Provider      *Provider
	TokenLifetime time.Duration
}

func LoadConfig(getenv func(string) string) (Config, error) {
	config := Config{Listen: defaultListen, Data: defaultData, Accounts: true, TokenLifetime: defaultTokenLifetime}
	address, err := publicAddress(envURL, getenv(envURL))

	if err != nil {
		return Config{}, err
	}

	if parsed, _ := url.Parse(address); parsed.Path != "" {
		return Config{}, fmt.Errorf("config: %s can't have a path", envURL)
	}

	config.URL = address

	if listen := getenv(envListen); listen != "" {
		config.Listen = listen
	}

	if data := getenv(envData); data != "" {
		config.Data = data
	}

	if raw := getenv(envAccounts); raw != "" {
		if config.Accounts, err = strconv.ParseBool(raw); err != nil {
			return Config{}, fmt.Errorf("config: %s must be true or false", envAccounts)
		}
	}

	if raw := getenv(envTokenLifetime); raw != "" {
		if config.TokenLifetime, err = time.ParseDuration(raw); err != nil || config.TokenLifetime <= 0 {
			return Config{}, fmt.Errorf("config: %s must be a duration such as 10m", envTokenLifetime)
		}
	}

	if config.Provider, err = loadProvider(getenv); err != nil {
		return Config{}, err
	}

	if !config.Accounts && config.Provider == nil {
		return Config{}, errNoSignIn
	}

	return config, nil
}

func loadProvider(getenv func(string) string) (*Provider, error) {
	issuer, clientID := strings.TrimSpace(getenv(envIssuer)), strings.TrimSpace(getenv(envClientID))

	if issuer == "" && clientID == "" {
		return nil, nil
	}

	if clientID == "" {
		return nil, fmt.Errorf("config: %s is missing", envClientID)
	}

	if _, err := publicAddress(envIssuer, issuer); err != nil {
		return nil, err
	}

	provider := &Provider{Name: strings.TrimSpace(getenv(envName)), Issuer: issuer, ClientID: clientID}

	if provider.Name == "" {
		provider.Name = defaultName
	}

	return provider, nil
}

func publicAddress(name, raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))

	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("config: %s must be an address such as https://sync.example.com", name)
	}

	if parsed.Scheme != schemeHTTPS && (parsed.Scheme != schemeHTTP || !isLoopback(parsed.Hostname())) {
		return "", fmt.Errorf("config: %s must use https", name)
	}

	return strings.TrimRight(parsed.String(), "/"), nil
}

func isLoopback(host string) bool {
	address := net.ParseIP(host)
	return host == "localhost" || (address != nil && address.IsLoopback())
}
