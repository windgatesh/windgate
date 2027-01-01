package syncserver

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/windgatesh/windgate/internal/syncserver/db/gen"
)

const (
	maxVault      = 32 << 20
	headerETag    = "ETag"
	headerMatch   = "If-Match"
	headerNoMatch = "If-None-Match"
	anyVersion    = "*"
)

func (server *Server) getVault(writer http.ResponseWriter, request *http.Request) {
	owner, ok := server.owner(writer, request)

	if !ok {
		return
	}

	saved, err := server.queries.Vault(request.Context(), gen.VaultParams{Issuer: owner.issuer, Subject: owner.subject})

	if errors.Is(err, sql.ErrNoRows) {
		respondError(writer, http.StatusNotFound, "nothing synced yet")
		return
	}

	if err != nil {
		server.fail(writer, "vaults: load", err)
		return
	}

	writer.Header().Set(headerETag, strconv.Quote(saved.Version))
	writer.Header().Set(headerCache, noStore)
	writer.Header().Set(headerContentType, typeSealed)
	writer.Write(saved.Sealed)
}

func (server *Server) putVault(writer http.ResponseWriter, request *http.Request) {
	owner, ok := server.owner(writer, request)

	if !ok {
		return
	}

	expected, creating := strings.Trim(request.Header.Get(headerMatch), `"`), request.Header.Get(headerNoMatch) == anyVersion

	if (expected == "") == !creating {
		respondError(writer, http.StatusPreconditionRequired, "send If-Match with the version you read, or If-None-Match: *")
		return
	}

	sealed, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, maxVault))

	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		respondError(writer, http.StatusRequestEntityTooLarge, "the vault is too large")
		return
	}

	if err != nil || len(sealed) == 0 {
		respondError(writer, http.StatusBadRequest, "the vault didn't arrive whole")
		return
	}

	version, now := rand.Text(), server.now().Unix()
	var saved int64

	if creating {
		saved, err = server.queries.CreateVault(request.Context(), gen.CreateVaultParams{Issuer: owner.issuer, Subject: owner.subject, Version: version, Sealed: sealed, Updated: now})
	}

	if !creating {
		saved, err = server.queries.ReplaceVault(request.Context(), gen.ReplaceVaultParams{Issuer: owner.issuer, Subject: owner.subject, Version: version, Sealed: sealed, Updated: now, Expected: expected})
	}

	if err != nil {
		server.fail(writer, "vaults: save", err)
		return
	}

	if saved == 0 {
		respondError(writer, http.StatusPreconditionFailed, "another device synced first")
		return
	}

	writer.Header().Set(headerETag, strconv.Quote(version))
	writer.WriteHeader(http.StatusNoContent)
}

func (server *Server) fail(writer http.ResponseWriter, message string, err error) {
	server.log.Error(message, slog.Any("error", err))
	respondError(writer, http.StatusInternalServerError, "something failed on the server")
}
