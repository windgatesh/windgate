package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/windgatesh/windgate/internal/core/apptheme"
	"github.com/windgatesh/windgate/internal/core/update"
)

const (
	MarketURL  = "https://raw.githubusercontent.com/windgatesh/marketplace/registry/"
	MarketRepo = "https://github.com/windgatesh/marketplace"

	IndexFile     = "index.json"
	ArchiveFolder = "archives"
	indexFormat   = 1
	maxIndex      = 8 << 20
	hashInName    = 12
	marketTimeout = 60 * time.Second
	marketAgent   = "Windgate"
)

var (
	ErrMarket   = errors.New("plugin: the marketplace couldn't be read")
	ErrChecksum = errors.New("plugin: the download doesn't match the marketplace")
)

type Listing struct {
	Manifest
	Archive string           `json:"archive"`
	SHA256  string           `json:"sha256"`
	Size    int              `json:"size"`
	Looks   []apptheme.Theme `json:"looks,omitempty"`
}

type Catalog struct {
	Plugins   []Listing
	Withdrawn []Withdrawal
}

type index struct {
	Format    int               `json:"format"`
	Plugins   []json.RawMessage `json:"plugins"`
	Withdrawn []json.RawMessage `json:"withdrawn"`
}

type Market struct {
	base   string
	client *http.Client
}

func NewMarket(base string) *Market {
	return &Market{base: base, client: &http.Client{Timeout: marketTimeout}}
}

func (market *Market) List(ctx context.Context) (Catalog, error) {
	data, err := market.get(ctx, IndexFile, maxIndex)

	if err != nil {
		return Catalog{}, err
	}

	return ParseIndex(data)
}

func ParseIndex(data []byte) (Catalog, error) {
	var document index

	if err := json.Unmarshal(data, &document); err != nil || document.Format != indexFormat {
		return Catalog{}, ErrMarket
	}

	catalog := Catalog{Plugins: make([]Listing, 0, len(document.Plugins))}

	for _, raw := range document.Withdrawn {
		var withdrawal Withdrawal

		if json.Unmarshal(raw, &withdrawal) == nil && withdrawal.problem() == "" {
			catalog.Withdrawn = append(catalog.Withdrawn, withdrawal)
		}
	}

	seen := map[string]struct{}{}

	for _, raw := range document.Plugins {
		var listing Listing

		if json.Unmarshal(raw, &listing) != nil || listing.API > APIVersion || listing.problem() != "" {
			continue
		}

		if _, taken := seen[listing.ID]; taken || !validPath(listing.Archive) || withdrawnReason(catalog.Withdrawn, listing.Manifest) != "" {
			continue
		}

		seen[listing.ID] = struct{}{}
		catalog.Plugins = append(catalog.Plugins, listing)
	}

	return catalog, nil
}

func (market *Market) Download(ctx context.Context, listing Listing) (Package, error) {
	data, err := market.get(ctx, listing.Archive, MaxArchive)

	if err != nil {
		return Package{}, err
	}

	if sum := sha256.Sum256(data); !strings.EqualFold(hex.EncodeToString(sum[:]), listing.SHA256) {
		return Package{}, ErrChecksum
	}

	pack, err := ReadPackage(listing.Archive, data)

	if err != nil {
		return Package{}, err
	}

	if !listing.describes(pack.Manifest) {
		return Package{}, ErrChecksum
	}

	return pack, nil
}

func (listing Listing) describes(manifest Manifest) bool {
	wanted, got := listing.Access(), manifest.Access()
	return listing.ID == manifest.ID && listing.Version == manifest.Version && wanted.Covers(got) && got.Covers(wanted)
}

func (market *Market) get(ctx context.Context, name string, limit int64) ([]byte, error) {
	link, err := url.JoinPath(market.base, name)

	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMarket, err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)

	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMarket, err)
	}

	request.Header.Set(agentHeader, marketAgent)
	response, err := market.client.Do(request)

	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMarket, err)
	}

	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: %s", ErrMarket, response.Status)
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))

	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrMarket, err)
	}

	if int64(len(data)) > limit {
		return nil, ErrTooLarge
	}

	return data, nil
}

func (listing Listing) Updates(item Item) bool {
	return item.Market && listing.ID == item.Manifest.ID && update.Newer(listing.Version, item.Manifest.Version)
}

func BuildIndex(packs []Package, withdrawn []Withdrawal) ([]byte, map[string][]byte, error) {
	packs = slices.Clone(packs)
	slices.SortFunc(packs, func(first, second Package) int { return strings.Compare(first.Manifest.ID, second.Manifest.ID) })
	archives := map[string][]byte{}
	document := struct {
		Format    int          `json:"format"`
		Plugins   []Listing    `json:"plugins"`
		Withdrawn []Withdrawal `json:"withdrawn,omitempty"`
	}{Format: indexFormat, Plugins: []Listing{}, Withdrawn: withdrawn}

	for _, pack := range packs {
		if withdrawnReason(withdrawn, pack.Manifest) != "" {
			continue
		}

		data, err := pack.Zip()

		if err != nil {
			return nil, nil, err
		}

		themes, err := pack.AppThemes()

		if err != nil {
			return nil, nil, err
		}

		sum := sha256.Sum256(data)
		hash := hex.EncodeToString(sum[:])
		listing := Listing{Manifest: pack.Manifest, SHA256: hash, Size: len(data)}
		listing.Archive = path.Join(ArchiveFolder, pack.Manifest.ID+"-"+pack.Manifest.Version+"-"+hash[:hashInName]+zipExtension)

		for _, theme := range themes {
			listing.Looks = append(listing.Looks, theme.Theme)
		}

		archives[listing.Archive] = data
		document.Plugins = append(document.Plugins, listing)
	}

	data, err := json.MarshalIndent(document, "", "  ")

	if err != nil {
		return nil, nil, fmt.Errorf("plugin: encode index: %w", err)
	}

	return append(data, '\n'), archives, nil
}
