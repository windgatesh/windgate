package syncserver

import (
	"context"
	"crypto"
	"database/sql"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"

	"github.com/windgatesh/windgate/internal/syncserver/db/gen"
)

const (
	pathInfo      = "/v1/info"
	pathVault     = "/v1/vault"
	pathHealth    = "/healthz"
	pathDiscovery = "/.well-known/openid-configuration"
	pathKeys      = "/oauth/keys"
	pathAuthorize = "/oauth/authorize"
	pathToken     = "/oauth/token"
	pathRevoke    = "/oauth/revoke"
)

type Options struct {
	Config Config
	Pool   *sql.DB
	Log    *slog.Logger
	Now    func() time.Time
}

type Server struct {
	config   Config
	log      *slog.Logger
	now      func() time.Time
	queries  *gen.Queries
	accounts *Accounts
	key      jose.JSONWebKey
	own      *oidc.IDTokenVerifier
	external *external

	mu    sync.Mutex
	codes map[string]grant
}

func New(ctx context.Context, options Options) (*Server, error) {
	server := &Server{
		config:   options.Config,
		log:      options.Log,
		now:      options.Now,
		queries:  gen.New(options.Pool),
		accounts: NewAccounts(options.Pool, options.Config.URL),
		codes:    map[string]grant{},
	}

	if server.now == nil {
		server.now = time.Now
	}

	server.accounts.now = server.now
	key, err := loadSigningKey(ctx, server.queries)

	if err != nil {
		return nil, err
	}

	public := key.Public()
	server.key = key
	server.own = oidc.NewVerifier(options.Config.URL, &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{public.Key}}, &oidc.Config{
		ClientID:             ClientID,
		SupportedSigningAlgs: []string{oidc.ES256},
		Now:                  server.now,
	})

	if provider := options.Config.Provider; provider != nil {
		server.external = &external{provider: *provider, now: server.now}
	}

	return server, nil
}

func (server *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+pathHealth, func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET "+pathInfo, server.info)
	mux.HandleFunc("GET "+pathVault, server.getVault)
	mux.HandleFunc("PUT "+pathVault, server.putVault)

	if server.config.Accounts {
		mux.HandleFunc("GET "+pathDiscovery, server.discovery)
		mux.HandleFunc("GET "+pathKeys, server.publicKeys)
		mux.HandleFunc("GET "+pathAuthorize, server.showLogin)
		mux.HandleFunc("POST "+pathAuthorize, server.login)
		mux.HandleFunc("POST "+pathToken, server.token)
		mux.HandleFunc("POST "+pathRevoke, server.revoke)
	}

	return mux
}

func (server *Server) info(writer http.ResponseWriter, _ *http.Request) {
	providers := []Provider{}

	if server.config.Accounts {
		providers = append(providers, Provider{Name: ownName, Issuer: server.config.URL, ClientID: ClientID})
	}

	if server.config.Provider != nil {
		providers = append(providers, *server.config.Provider)
	}

	respondJSON(writer, http.StatusOK, map[string]any{"service": "windgate-sync", "providers": providers})
}
