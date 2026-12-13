package main

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/audit"
	"github.com/shopclass/commerce/platform/dbx"
	"github.com/shopclass/commerce/platform/eventbus"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/ids"
	"github.com/shopclass/commerce/platform/migrate"
	"github.com/shopclass/commerce/platform/principal"
	"github.com/shopclass/commerce/platform/s3"
	"github.com/shopclass/commerce/platform/staff"
)

//go:embed migrations/*.sql
var migrations embed.FS

// demoCatalog is development data only; see CATALOG_SEED_DEMO_DATA.
//
//go:embed seed/demo_catalog.sql
var demoCatalog string

const (
	defaultCatalogPageSize  = 24
	defaultSellerPageSize   = 50
	maxCatalogPageSize      = 100
	maxCatalogOffset        = 1_000_000
	maxListingRequestBytes  = 32 * 1024
	maxListingSKUChars      = 120
	maxListingNameChars     = 160
	maxListingBrandChars    = 120
	maxListingDescription   = 2000
	maxListingCategoryChars = 80
	maxProductImages        = 12
	maxProductImageURL      = 2048
	maxImageAltRunes        = 150
	maxHomepageRequestBytes = 128 * 1024
	maxHomepageSections     = 20
	maxHomepageProducts     = 8
	maxHomepageItems        = 8
)

type homepageConfiguration struct {
	Sections []homepageSection `json:"sections"`
}
type homepageItem struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}
type homepageSection struct {
	ID          string         `json:"id"`
	Type        string         `json:"type"`
	Enabled     bool           `json:"enabled"`
	Title       string         `json:"title"`
	Description string         `json:"description"`
	ProductIDs  []string       `json:"productIds"`
	Category    string         `json:"category"`
	Categories  []string       `json:"categories"`
	Items       []homepageItem `json:"items"`
	CTA         homepageCTA    `json:"cta"`
}
type homepageCTA struct {
	Label string `json:"label"`
	Href  string `json:"href"`
}
type homepageAdminResponse struct {
	Draft       *homepageConfiguration `json:"draft"`
	Published   *homepageConfiguration `json:"published"`
	UpdatedAt   *time.Time             `json:"updatedAt"`
	PublishedAt *time.Time             `json:"publishedAt"`
}

type product struct {
	ID                               string            `json:"id"`
	SKU                              string            `json:"sku"`
	Name                             string            `json:"name"`
	BrandName                        string            `json:"brandName,omitempty"`
	Description                      string            `json:"description,omitempty"`
	Details                          map[string]string `json:"details,omitempty"`
	SourceURL                        string            `json:"sourceUrl,omitempty"`
	PriceMinor                       int64             `json:"priceMinor"`
	CompareAtPriceMinor              *int64            `json:"compareAtPriceMinor,omitempty"`
	Currency                         string            `json:"currency"`
	MerchantID                       string            `json:"merchantId"`
	MerchantName                     string            `json:"merchantName"`
	MerchantType                     string            `json:"merchantType"`
	Category                         string            `json:"category"`
	ImageURLs                        []string          `json:"imageUrls,omitempty"`
	ImageAlts                        []string          `json:"imageAlts,omitempty"`
	EstimatedDeliveryMinBusinessDays *int              `json:"estimatedDeliveryMinBusinessDays,omitempty"`
	EstimatedDeliveryMaxBusinessDays *int              `json:"estimatedDeliveryMaxBusinessDays,omitempty"`
	Published                        bool              `json:"published"`
	ListingStatus                    string            `json:"listingStatus"`
	CreatedAt                        time.Time         `json:"-"`
}
type listingRequest struct {
	SKU                              string   `json:"sku"`
	Name                             string   `json:"name"`
	BrandName                        string   `json:"brandName"`
	Description                      string   `json:"description"`
	PriceMinor                       int64    `json:"priceMinor"`
	CompareAtPriceMinor              *int64   `json:"compareAtPriceMinor"`
	Currency                         string   `json:"currency"`
	Category                         string   `json:"category"`
	ImageURLs                        []string `json:"imageUrls"`
	ImageAlts                        []string `json:"imageAlts"`
	EstimatedDeliveryMinBusinessDays *int     `json:"estimatedDeliveryMinBusinessDays"`
	EstimatedDeliveryMaxBusinessDays *int     `json:"estimatedDeliveryMaxBusinessDays"`
	// TaxCategory: STANDARD (default), REDUCED or EXEMPT. Empty keeps the
	// current category when editing.
	TaxCategory string `json:"taxCategory"`
}

func normalizedTaxCategory(value string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(value)) {
	case "":
		return "", true
	case "STANDARD", "REDUCED", "EXEMPT":
		return strings.ToUpper(strings.TrimSpace(value)), true
	default:
		return "", false
	}
}

type catalog struct {
	db    *pgxpool.Pool
	media mediaStore // nil when S3_ENDPOINT is not set: uploads are refused
}

const maxEstimatedDeliveryBusinessDays = 60

func main() {
	httpx.RefuseDevelopmentSecrets()
	ctx, stop := httpx.NewSignalContext()
	defer stop()
	db := connect(ctx, requiredEnv("DATABASE_URL"))
	defer db.Close()
	if err := migrate.Apply(ctx, db, migrations, "migrations"); err != nil {
		log.Fatal(err)
	}
	if os.Getenv("CATALOG_SEED_DEMO_DATA") == "true" {
		if _, err := db.Exec(ctx, demoCatalog); err != nil {
			log.Fatalf("seed demo catalogue: %v", err)
		}
		slog.Warn("demo catalogue seeded (CATALOG_SEED_DEMO_DATA=true); never enable in production")
	}
	c := &catalog{db: db}
	if os.Getenv("S3_ENDPOINT") != "" {
		store, err := s3.FromEnv()
		if err != nil {
			log.Fatal(err)
		}
		c.media = store
		go ensureMediaBucket(ctx, store)
		go c.cleanUpUnusedMediaDaily(ctx)
	}
	go relay(ctx, db, requiredEnv("KAFKA_BOOTSTRAP_SERVERS"))
	go consumeSellerEvents(ctx, c, requiredEnv("KAFKA_BOOTSTRAP_SERVERS"))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", c.health)
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", c.health)
	mux.HandleFunc("GET /v1/products", c.list)
	mux.HandleFunc("GET /v1/products/{id}", c.getProduct)
	mux.HandleFunc("GET /v1/homepage", c.publishedHomepage)
	mux.HandleFunc("GET /v1/admin/homepage", c.adminHomepage)
	mux.HandleFunc("PUT /v1/admin/homepage/draft", c.saveHomepageDraft)
	mux.HandleFunc("POST /v1/admin/homepage/publish", c.publishHomepageDraft)
	mux.HandleFunc("POST /v1/products", c.create)
	mux.HandleFunc("POST /v1/seller/media", c.uploadMedia)
	mux.HandleFunc("GET /v1/media/{key...}", c.serveMedia)
	mux.HandleFunc("PUT /v1/products/{id}", c.edit)
	mux.HandleFunc("GET /v1/seller/products", c.sellerListings)
	mux.HandleFunc("POST /v1/seller/products/{id}/submit", c.submitListing)
	mux.HandleFunc("GET /v1/seller/products/{id}/stock", c.sellerStock)
	mux.HandleFunc("PUT /v1/seller/products/{id}/stock", c.sellerStock)
	mux.HandleFunc("GET /v1/admin/products", c.pendingListings)
	mux.HandleFunc("POST /v1/admin/products/{id}/approve", c.approveListing)
	mux.HandleFunc("POST /v1/admin/products/{id}/reject", c.rejectListing)
	mux.HandleFunc("POST /v1/admin/products/{id}/suspend", c.suspendListing)
	slog.Info("catalog listening", "address", ":8081")
	if err := httpx.Serve(ctx, httpx.NewServer(":8081", httpx.Correlation(principal.Protect(httpx.WithPoolAndOutboxMetrics(mux, os.Getenv("METRICS_TOKEN"), db))))); err != nil {
		log.Fatal(err)
	}
}

func requiredEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("%s is required", key)
	}
	return v
}
func connect(ctx context.Context, url string) *pgxpool.Pool {
	var p *pgxpool.Pool
	var err error
	for deadline := time.Now().Add(45 * time.Second); time.Now().Before(deadline); time.Sleep(time.Second) {
		p, err = dbx.NewPool(ctx, url)
		if err == nil {
			err = dbx.Ping(ctx, p)
			if err == nil {
				return p
			}
			p.Close()
		}
	}
	log.Fatalf("connect database: %v", err)
	return nil
}
func (c *catalog) health(w http.ResponseWriter, r *http.Request) {
	if err := dbx.Ping(r.Context(), c.db); err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "ok"})
}

func (c *catalog) publishedHomepage(w http.ResponseWriter, r *http.Request) {
	var content []byte
	err := c.db.QueryRow(r.Context(), `SELECT published_config FROM homepage_content WHERE id=1 AND published_config IS NOT NULL`).Scan(&content)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.JSON(w, 200, map[string]any{"config": nil})
		return
	}
	if err != nil {
		httpx.Error(w, 503, "homepage content unavailable")
		return
	}
	var config homepageConfiguration
	if err := json.Unmarshal(content, &config); err != nil {
		httpx.Error(w, 500, "homepage content is invalid")
		return
	}
	httpx.JSON(w, 200, map[string]any{"config": config})
}

func (c *catalog) adminHomepage(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.CatalogModerate) {
		return
	}
	var draftJSON, publishedJSON []byte
	var updatedAt, publishedAt *time.Time
	err := c.db.QueryRow(r.Context(), `SELECT draft_config,published_config,updated_at,published_at
		FROM homepage_content WHERE id=1`).Scan(&draftJSON, &publishedJSON, &updatedAt, &publishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.JSON(w, 200, homepageAdminResponse{})
		return
	}
	if err != nil {
		httpx.Error(w, 503, "homepage content unavailable")
		return
	}
	draft, err := decodeHomepageJSON(draftJSON)
	if err != nil {
		httpx.Error(w, 500, "homepage draft is invalid")
		return
	}
	published, err := decodeHomepageJSON(publishedJSON)
	if err != nil {
		httpx.Error(w, 500, "published homepage is invalid")
		return
	}
	httpx.JSON(w, 200, homepageAdminResponse{
		Draft: draft, Published: published, UpdatedAt: updatedAt, PublishedAt: publishedAt,
	})
}

func (c *catalog) saveHomepageDraft(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.CatalogModerate) {
		return
	}
	config, ok := decodeHomepageRequest(w, r)
	if !ok {
		return
	}
	content, err := json.Marshal(config)
	if err != nil {
		httpx.Error(w, 400, "invalid homepage configuration")
		return
	}
	_, err = c.db.Exec(r.Context(), `INSERT INTO homepage_content (id,draft_config,updated_at)
		VALUES (1,$1,now()) ON CONFLICT (id) DO UPDATE
		SET draft_config=EXCLUDED.draft_config,updated_at=now()`, content)
	if err != nil {
		httpx.Error(w, 503, "could not save homepage draft")
		return
	}
	httpx.JSON(w, 200, map[string]any{"draft": config})
}

func (c *catalog) publishHomepageDraft(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.CatalogModerate) {
		return
	}
	tx, err := c.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "could not publish homepage")
		return
	}
	defer tx.Rollback(r.Context())
	var content []byte
	var publishedAt time.Time
	err = tx.QueryRow(r.Context(), `UPDATE homepage_content
		SET published_config=draft_config,published_at=now()
		WHERE id=1 AND draft_config IS NOT NULL
		RETURNING published_config,published_at`).Scan(&content, &publishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, 409, "save a homepage draft before publishing")
		return
	}
	if err != nil {
		httpx.Error(w, 503, "could not publish homepage")
		return
	}
	var config homepageConfiguration
	if err := json.Unmarshal(content, &config); err != nil {
		httpx.Error(w, 500, "homepage draft is invalid")
		return
	}
	if err := audit.Record(r.Context(), tx, r, "catalog", "homepage.publish", "homepage", "homepage", ""); err != nil {
		httpx.Error(w, 503, "could not record the activity log")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 503, "could not publish homepage")
		return
	}
	httpx.JSON(w, 200, map[string]any{"published": config, "publishedAt": publishedAt})
}

func decodeHomepageJSON(content []byte) (*homepageConfiguration, error) {
	if len(content) == 0 {
		return nil, nil
	}
	var config homepageConfiguration
	if err := json.Unmarshal(content, &config); err != nil {
		return nil, err
	}
	normalizeHomepageConfiguration(&config)
	return &config, nil
}

func decodeHomepageRequest(w http.ResponseWriter, r *http.Request) (homepageConfiguration, bool) {
	var config homepageConfiguration
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxHomepageRequestBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			httpx.Error(w, 413, "homepage request exceeds the maximum size")
		} else {
			httpx.Error(w, 400, "invalid homepage configuration")
		}
		return config, false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		httpx.Error(w, 400, "homepage request must contain one JSON object")
		return config, false
	}
	if !validHomepageConfiguration(config) {
		httpx.Error(w, 400, "homepage configuration contains invalid sections")
		return config, false
	}
	normalizeHomepageConfiguration(&config)
	return config, true
}

func normalizeHomepageConfiguration(config *homepageConfiguration) {
	for index := range config.Sections {
		if config.Sections[index].ProductIDs == nil {
			config.Sections[index].ProductIDs = []string{}
		}
		if config.Sections[index].Categories == nil {
			config.Sections[index].Categories = []string{}
		}
		if config.Sections[index].Items == nil {
			config.Sections[index].Items = []homepageItem{}
		}
	}
}

func validHomepageConfiguration(config homepageConfiguration) bool {
	if len(config.Sections) == 0 || len(config.Sections) > maxHomepageSections {
		return false
	}
	ids := make(map[string]struct{}, len(config.Sections))
	hasEnabledSection := false
	for _, section := range config.Sections {
		if !validHomepageIdentifier(section.ID) || len(section.Type) == 0 ||
			strings.TrimSpace(section.Title) == "" || utf8.RuneCountInString(section.Title) > 160 ||
			utf8.RuneCountInString(section.Description) > 1200 {
			return false
		}
		if _, exists := ids[section.ID]; exists {
			return false
		}
		ids[section.ID] = struct{}{}
		hasEnabledSection = hasEnabledSection || section.Enabled
		switch section.Type {
		case "hero", "category_campaigns", "product_collection", "offers", "category_products",
			"category_links", "promo_banner", "editorial", "trust_points", "popular_products",
			"product_discovery", "seller_directory", "shopping_guide":
		default:
			return false
		}
		if len(section.ProductIDs) > maxHomepageProducts ||
			len(section.Categories) > maxHomepageProducts || len(section.Items) > maxHomepageItems {
			return false
		}
		seenProducts := make(map[string]struct{}, len(section.ProductIDs))
		for _, productID := range section.ProductIDs {
			if !validHomepageIdentifier(productID) {
				return false
			}
			if _, exists := seenProducts[productID]; exists {
				return false
			}
			seenProducts[productID] = struct{}{}
		}
		seenCategories := make(map[string]struct{}, len(section.Categories))
		for _, category := range section.Categories {
			if len(strings.TrimSpace(category)) == 0 || utf8.RuneCountInString(category) > 120 {
				return false
			}
			if _, exists := seenCategories[category]; exists {
				return false
			}
			seenCategories[category] = struct{}{}
		}
		for _, item := range section.Items {
			if strings.TrimSpace(item.Title) == "" ||
				utf8.RuneCountInString(item.Title) > 160 ||
				utf8.RuneCountInString(item.Description) > 500 {
				return false
			}
		}
		if section.Type == "category_products" &&
			(utf8.RuneCountInString(section.Category) == 0 || utf8.RuneCountInString(section.Category) > 120) {
			return false
		}
		if section.CTA.Label != "" || section.CTA.Href != "" {
			if utf8.RuneCountInString(section.CTA.Label) > 80 ||
				(section.CTA.Href != "" &&
					(utf8.RuneCountInString(section.CTA.Label) == 0 || !validHomepagePath(section.CTA.Href))) {
				return false
			}
		}
	}
	return hasEnabledSection
}

func validHomepageIdentifier(value string) bool {
	if len(value) == 0 || len(value) > 80 {
		return false
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= '0' && char <= '9') || char == '-' || char == '_' {
			continue
		}
		return false
	}
	return true
}

func validHomepagePath(value string) bool {
	if len(value) == 0 || len(value) > 300 || value[0] != '/' || strings.HasPrefix(value, "//") ||
		strings.ContainsAny(value, "\\\r\n") {
		return false
	}
	return true
}

func (c *catalog) list(w http.ResponseWriter, r *http.Request) {
	limit, err := queryInt(r, "limit", defaultCatalogPageSize)
	if err != nil || limit < 1 || limit > maxCatalogPageSize {
		httpx.Error(w, 400, "limit must be between 1 and 100")
		return
	}
	relatedTo := strings.TrimSpace(r.URL.Query().Get("relatedTo"))
	if relatedTo != "" {
		if r.URL.Query().Has("offset") || r.URL.Query().Has("cursor") {
			httpx.Error(w, 400, "related product queries do not support pagination")
			return
		}
		c.listRelated(w, r, relatedTo, limit)
		return
	}
	cursorValue := r.URL.Query().Get("cursor")
	cursor, err := parseCatalogCursor(cursorValue)
	if err != nil {
		httpx.Error(w, 400, "invalid pagination cursor")
		return
	}

	var rows pgx.Rows
	if cursor == nil {
		offset, err := queryInt(r, "offset", 0)
		if err != nil || offset < 0 || offset > maxCatalogOffset {
			httpx.Error(w, 400, "offset must be a non-negative integer")
			return
		}
		rows, err = c.db.Query(r.Context(), `SELECT id,sku,name,brand_name,description,details,source_url,price_minor,compare_at_price_minor,currency,merchant_id,merchant_name,merchant_type,category,image_urls,image_alts,estimated_delivery_min_business_days,estimated_delivery_max_business_days,published,listing_status,created_at
			FROM products WHERE published AND listing_status='PUBLISHED'
			ORDER BY created_at DESC,id DESC LIMIT $1 OFFSET $2`, limit+1, offset)
	} else {
		rows, err = c.db.Query(r.Context(), `SELECT id,sku,name,brand_name,description,details,source_url,price_minor,compare_at_price_minor,currency,merchant_id,merchant_name,merchant_type,category,image_urls,image_alts,estimated_delivery_min_business_days,estimated_delivery_max_business_days,published,listing_status,created_at
			FROM products WHERE published AND listing_status='PUBLISHED'
			  AND (created_at,id) < ($2,$3)
			ORDER BY created_at DESC,id DESC LIMIT $1`, limit+1, cursor.CreatedAt, cursor.ID)
	}
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer rows.Close()
	out := make([]product, 0, limit)
	for rows.Next() {
		var p product
		if err := rows.Scan(&p.ID, &p.SKU, &p.Name, &p.BrandName, &p.Description, &p.Details, &p.SourceURL, &p.PriceMinor, &p.CompareAtPriceMinor, &p.Currency, &p.MerchantID, &p.MerchantName, &p.MerchantType, &p.Category, &p.ImageURLs, &p.ImageAlts, &p.EstimatedDeliveryMinBusinessDays, &p.EstimatedDeliveryMaxBusinessDays, &p.Published, &p.ListingStatus, &p.CreatedAt); err != nil {
			httpx.Error(w, 503, "database unavailable")
			return
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	hasMore := len(out) > limit
	if hasMore {
		last := out[limit-1]
		out = out[:limit]
		w.Header().Set("X-Next-Cursor", encodeCatalogCursor(last.CreatedAt, last.ID))
	}
	w.Header().Set("X-Has-More", strconv.FormatBool(hasMore))
	httpx.JSON(w, 200, out)
}

func (c *catalog) listRelated(w http.ResponseWriter, r *http.Request, productID string, limit int) {
	rows, err := c.db.Query(r.Context(), `WITH source AS (
			SELECT category,merchant_id,merchant_type,price_minor,currency
			FROM products
			WHERE id=$1 AND published AND listing_status='PUBLISHED'
		)
		SELECT p.id,p.sku,p.name,p.brand_name,p.description,p.details,p.source_url,p.price_minor,p.compare_at_price_minor,p.currency,p.merchant_id,p.merchant_name,
		       p.merchant_type,p.category,p.image_urls,p.image_alts,p.estimated_delivery_min_business_days,p.estimated_delivery_max_business_days,p.published,p.listing_status,p.created_at
		FROM products p CROSS JOIN source s
		WHERE p.id<>$1 AND p.published AND p.listing_status='PUBLISHED'
		  AND p.currency=s.currency
		  AND (LOWER(p.category)=LOWER(s.category) OR p.merchant_id=s.merchant_id)
		ORDER BY (
			CASE WHEN LOWER(p.category)=LOWER(s.category) THEN 8 ELSE 0 END +
			CASE WHEN p.merchant_id=s.merchant_id THEN 2 ELSE 0 END +
			CASE WHEN p.merchant_type=s.merchant_type THEN 1 ELSE 0 END +
			CASE WHEN ABS(p.price_minor::numeric-s.price_minor::numeric)
				<= GREATEST(s.price_minor,1)::numeric*0.3 THEN 1 ELSE 0 END
		) DESC,
		ABS(p.price_minor::numeric-s.price_minor::numeric)
			/ GREATEST(s.price_minor,1)::numeric ASC,
		p.name ASC,p.id ASC
		LIMIT $2`, productID, limit+1)
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer rows.Close()
	out := make([]product, 0, limit+1)
	for rows.Next() {
		var p product
		if err := rows.Scan(&p.ID, &p.SKU, &p.Name, &p.BrandName, &p.Description, &p.Details, &p.SourceURL, &p.PriceMinor, &p.CompareAtPriceMinor, &p.Currency, &p.MerchantID, &p.MerchantName, &p.MerchantType, &p.Category, &p.ImageURLs, &p.ImageAlts, &p.EstimatedDeliveryMinBusinessDays, &p.EstimatedDeliveryMaxBusinessDays, &p.Published, &p.ListingStatus, &p.CreatedAt); err != nil {
			httpx.Error(w, 503, "database unavailable")
			return
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	hasMore := len(out) > limit
	if hasMore {
		out = out[:limit]
	}
	w.Header().Set("X-Has-More", strconv.FormatBool(hasMore))
	httpx.JSON(w, 200, out)
}

type catalogCursor struct {
	CreatedAt time.Time
	ID        string
}

func encodeCatalogCursor(createdAt time.Time, id string) string {
	payload := createdAt.UTC().Format(time.RFC3339Nano) + "\n" + id
	return base64.RawURLEncoding.EncodeToString([]byte(payload))
}

func parseCatalogCursor(cursor string) (*catalogCursor, error) {
	cursor = strings.TrimSpace(cursor)
	if cursor == "" {
		return nil, nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, err
	}
	parts := strings.SplitN(string(payload), "\n", 2)
	if len(parts) != 2 || parts[1] == "" || len(parts[1]) > 128 {
		return nil, errors.New("invalid cursor payload")
	}
	createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return nil, err
	}
	return &catalogCursor{CreatedAt: createdAt, ID: parts[1]}, nil
}

func queryInt(r *http.Request, name string, fallback int) (int, error) {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, err
	}
	return value, nil
}

func (c *catalog) getProduct(w http.ResponseWriter, r *http.Request) {
	var p product
	err := c.db.QueryRow(r.Context(), `SELECT id,sku,name,brand_name,description,details,source_url,price_minor,compare_at_price_minor,currency,merchant_id,merchant_name,merchant_type,category,image_urls,image_alts,estimated_delivery_min_business_days,estimated_delivery_max_business_days,published,listing_status
		FROM products WHERE id=$1 AND published AND listing_status='PUBLISHED'`, r.PathValue("id")).Scan(
		&p.ID, &p.SKU, &p.Name, &p.BrandName, &p.Description, &p.Details, &p.SourceURL, &p.PriceMinor, &p.CompareAtPriceMinor, &p.Currency,
		&p.MerchantID, &p.MerchantName, &p.MerchantType, &p.Category, &p.ImageURLs, &p.ImageAlts, &p.EstimatedDeliveryMinBusinessDays, &p.EstimatedDeliveryMaxBusinessDays, &p.Published, &p.ListingStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, 404, "product not found")
		return
	}
	if err != nil {
		httpx.Error(w, 500, "could not read product")
		return
	}
	httpx.JSON(w, 200, p)
}
func (c *catalog) create(w http.ResponseWriter, r *http.Request) {
	q, ok := decodeListingRequest(w, r)
	if !ok {
		return
	}
	seller, err := c.resolveSeller(r)
	if err != nil {
		httpx.Error(w, 403, err.Error())
		return
	}
	imageURLs, ok := normalizeProductImageURLs(q.ImageURLs, seller.ID)
	if !ok {
		httpx.Error(w, 400, "imageUrls must contain up to 12 HTTPS image URLs or photos uploaded by this shop")
		return
	}
	imageAlts, ok := normalizeImageAlts(q.ImageAlts, len(imageURLs))
	if !ok {
		httpx.Error(w, 400, "imageAlts must have at most one description of up to 150 characters per photo")
		return
	}
	p := product{
		ID: ids.New(), SKU: strings.TrimSpace(q.SKU), Name: strings.TrimSpace(q.Name),
		PriceMinor: q.PriceMinor, CompareAtPriceMinor: q.CompareAtPriceMinor, Currency: strings.ToUpper(q.Currency),
		BrandName: strings.TrimSpace(q.BrandName), Description: strings.TrimSpace(q.Description),
		EstimatedDeliveryMinBusinessDays: q.EstimatedDeliveryMinBusinessDays,
		EstimatedDeliveryMaxBusinessDays: q.EstimatedDeliveryMaxBusinessDays,
		MerchantID:                       seller.ID, MerchantName: seller.Name, MerchantType: "PARTNER",
		Category: strings.TrimSpace(q.Category), ImageURLs: imageURLs, ImageAlts: imageAlts, Published: false, ListingStatus: "DRAFT",
	}
	tx, err := c.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	taxCategory, _ := normalizedTaxCategory(q.TaxCategory)
	if taxCategory == "" {
		taxCategory = "STANDARD"
	}
	if _, err = tx.Exec(r.Context(), `INSERT INTO products(id,sku,name,brand_name,description,price_minor,currency,merchant_id,merchant_name,merchant_type,category,image_urls,estimated_delivery_min_business_days,estimated_delivery_max_business_days,published,seller_owner_id,listing_status,compare_at_price_minor,tax_category,image_alts) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`, p.ID, p.SKU, p.Name, p.BrandName, p.Description, p.PriceMinor, p.Currency, p.MerchantID, p.MerchantName, p.MerchantType, p.Category, p.ImageURLs, p.EstimatedDeliveryMinBusinessDays, p.EstimatedDeliveryMaxBusinessDays, p.Published, p.MerchantID, p.ListingStatus, p.CompareAtPriceMinor, taxCategory, nonNilStrings(p.ImageAlts)); err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			httpx.Error(w, 409, "product SKU already exists")
		} else {
			httpx.Error(w, 500, "could not save product")
		}
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not commit product")
		return
	}
	httpx.JSON(w, 201, p)
}

func decodeListingRequest(w http.ResponseWriter, r *http.Request) (listingRequest, bool) {
	var q listingRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxListingRequestBytes))
	if err := decoder.Decode(&q); err != nil {
		var maxBytesError *http.MaxBytesError
		if errors.As(err, &maxBytesError) {
			httpx.Error(w, 413, "listing request exceeds the maximum size")
			return q, false
		}
		httpx.Error(w, 400, "product, category, price, or offer price is invalid")
		return q, false
	}
	if !validListingRequest(q) {
		if q.CompareAtPriceMinor != nil && *q.CompareAtPriceMinor <= q.PriceMinor {
			httpx.Error(w, 400, "comparison price must exceed the current price")
		} else {
			httpx.Error(w, 400, "product, category, price, or delivery estimate is invalid")
		}
		return q, false
	}
	return q, true
}

func validListingRequest(q listingRequest) bool {
	sku := strings.TrimSpace(q.SKU)
	name := strings.TrimSpace(q.Name)
	brandName := strings.TrimSpace(q.BrandName)
	description := strings.TrimSpace(q.Description)
	category := strings.TrimSpace(q.Category)
	if _, ok := normalizedTaxCategory(q.TaxCategory); !ok {
		return false
	}
	return sku != "" && utf8.RuneCountInString(sku) <= maxListingSKUChars &&
		name != "" && utf8.RuneCountInString(name) <= maxListingNameChars &&
		utf8.RuneCountInString(brandName) <= maxListingBrandChars &&
		utf8.RuneCountInString(description) <= maxListingDescription &&
		category != "" && utf8.RuneCountInString(category) <= maxListingCategoryChars &&
		q.PriceMinor >= 0 && len(q.Currency) == 3 &&
		(q.CompareAtPriceMinor == nil || *q.CompareAtPriceMinor > q.PriceMinor) &&
		validDeliveryEstimate(q.EstimatedDeliveryMinBusinessDays, q.EstimatedDeliveryMaxBusinessDays)
}

func validDeliveryEstimate(minDays, maxDays *int) bool {
	if minDays == nil || maxDays == nil {
		return minDays == nil && maxDays == nil
	}
	return *minDays >= 1 && *maxDays >= *minDays && *maxDays <= maxEstimatedDeliveryBusinessDays
}

// normalizeProductImageURLs accepts up to 12 photos: public HTTPS addresses,
// or photos this seller uploaded (/media/products/<sellerID>/...), never
// another shop's uploads.
func normalizeProductImageURLs(imageURLs []string, sellerID string) ([]string, bool) {
	if len(imageURLs) > maxProductImages {
		return nil, false
	}
	normalized := make([]string, 0, len(imageURLs))
	for _, imageURL := range imageURLs {
		imageURL = strings.TrimSpace(imageURL)
		if ownMediaKey(imageURL, sellerID) != "" {
			normalized = append(normalized, imageURL)
			continue
		}
		parsed, err := url.Parse(imageURL)
		if err != nil || len(imageURL) == 0 || len(imageURL) > maxProductImageURL ||
			!parsed.IsAbs() || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil {
			return nil, false
		}
		normalized = append(normalized, imageURL)
	}
	return normalized, true
}

// normalizeImageAlts checks the sellers' photo descriptions (alt text), one
// per photo in the order of imageUrls: at most maxImageAltRunes characters,
// whitespace collapsed. Missing ones are "", so the list always lines up with
// the photos; a list of only "" is stored as none.
func normalizeImageAlts(alts []string, photos int) ([]string, bool) {
	if len(alts) > photos {
		return nil, false
	}
	normalized := make([]string, photos)
	described := false
	for i, alt := range alts {
		alt = strings.Join(strings.Fields(alt), " ")
		if utf8.RuneCountInString(alt) > maxImageAltRunes {
			return nil, false
		}
		normalized[i] = alt
		described = described || alt != ""
	}
	if !described {
		return nil, true
	}
	return normalized, true
}

// nonNilStrings stores nil as an empty array (the column is NOT NULL).
func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

type sellerIdentity struct {
	ID   string `json:"sellerId"`
	Name string `json:"sellerName"`
	// TermsAccepted: the shop accepted the seller terms; until it has, it
	// cannot send listings to review.
	TermsAccepted bool `json:"termsAccepted"`
}

func listingEditPolicy(ownerID, requesterID, status string) (string, bool) {
	if ownerID != requesterID {
		return "cross-seller", false
	}
	if status == "SUSPENDED" {
		return "suspended", false
	}
	return "", true
}

func (c *catalog) resolveSeller(r *http.Request) (sellerIdentity, error) {
	ownerID := r.Header.Get("X-Customer-ID")
	if ownerID == "" {
		return sellerIdentity{}, fmt.Errorf("approved seller account required")
	}
	url := os.Getenv("SELLERS_URL")
	secret := os.Getenv("AUTH_GATEWAY_SECRET")
	if url == "" || secret == "" {
		return sellerIdentity{}, fmt.Errorf("seller service is not configured")
	}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodGet, strings.TrimRight(url, "/")+"/internal/seller/resolve", nil)
	if err != nil {
		return sellerIdentity{}, fmt.Errorf("seller resolution unavailable")
	}
	request.Header.Set("X-Gateway-Auth", secret)
	request.Header.Set("X-User-ID", ownerID)
	response, err := (&http.Client{Timeout: 2 * time.Second}).Do(request)
	if err != nil {
		return sellerIdentity{}, fmt.Errorf("seller resolution unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return sellerIdentity{}, fmt.Errorf("approved seller account required")
	}
	var seller sellerIdentity
	if json.NewDecoder(response.Body).Decode(&seller) != nil || seller.ID == "" || seller.Name == "" {
		return sellerIdentity{}, fmt.Errorf("approved seller account required")
	}
	return seller, nil
}

func (c *catalog) sellerListings(w http.ResponseWriter, r *http.Request) {
	limit, cursor, err := parseSellerListingPage(r)
	if err != nil {
		httpx.Error(w, 400, err.Error())
		return
	}
	seller, err := c.resolveSeller(r)
	if err != nil {
		httpx.Error(w, 403, err.Error())
		return
	}

	var rows pgx.Rows
	if cursor == nil {
		rows, err = c.db.Query(r.Context(), `SELECT id,sku,name,brand_name,description,details,source_url,price_minor,compare_at_price_minor,currency,merchant_id,merchant_name,merchant_type,category,image_urls,image_alts,estimated_delivery_min_business_days,estimated_delivery_max_business_days,published,listing_status,created_at
			FROM products WHERE seller_owner_id=$1
			ORDER BY created_at DESC,id DESC LIMIT $2`, seller.ID, limit+1)
	} else {
		rows, err = c.db.Query(r.Context(), `SELECT id,sku,name,brand_name,description,details,source_url,price_minor,compare_at_price_minor,currency,merchant_id,merchant_name,merchant_type,category,image_urls,image_alts,estimated_delivery_min_business_days,estimated_delivery_max_business_days,published,listing_status,created_at
			FROM products WHERE seller_owner_id=$1 AND (created_at,id) < ($2,$3)
			ORDER BY created_at DESC,id DESC LIMIT $4`, seller.ID, cursor.CreatedAt, cursor.ID, limit+1)
	}
	if err != nil {
		httpx.Error(w, 500, "could not read seller listings")
		return
	}
	defer rows.Close()
	out := make([]product, 0, limit+1)
	for rows.Next() {
		var p product
		if rows.Scan(&p.ID, &p.SKU, &p.Name, &p.BrandName, &p.Description, &p.Details, &p.SourceURL, &p.PriceMinor, &p.CompareAtPriceMinor, &p.Currency, &p.MerchantID, &p.MerchantName, &p.MerchantType, &p.Category, &p.ImageURLs, &p.ImageAlts, &p.EstimatedDeliveryMinBusinessDays, &p.EstimatedDeliveryMaxBusinessDays, &p.Published, &p.ListingStatus, &p.CreatedAt) != nil {
			httpx.Error(w, 500, "could not decode seller listing")
			return
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, 500, "could not read seller listings")
		return
	}
	hasMore := len(out) > limit
	if hasMore {
		last := out[limit-1]
		out = out[:limit]
		w.Header().Set("X-Next-Cursor", encodeCatalogCursor(last.CreatedAt, last.ID))
	}
	w.Header().Set("X-Has-More", strconv.FormatBool(hasMore))
	httpx.JSON(w, 200, out)
}

func parseSellerListingPage(r *http.Request) (int, *catalogCursor, error) {
	limit, err := queryInt(r, "limit", defaultSellerPageSize)
	if err != nil || limit < 1 || limit > maxCatalogPageSize {
		return 0, nil, fmt.Errorf("limit must be between 1 and %d", maxCatalogPageSize)
	}
	cursor, err := parseCatalogCursor(r.URL.Query().Get("cursor"))
	if err != nil {
		return 0, nil, fmt.Errorf("invalid pagination cursor")
	}
	return limit, cursor, nil
}

func (c *catalog) submitListing(w http.ResponseWriter, r *http.Request) {
	seller, err := c.resolveSeller(r)
	if err != nil {
		httpx.Error(w, 403, err.Error())
		return
	}
	if !seller.TermsAccepted {
		httpx.Error(w, 409, "accept the seller terms before submitting listings")
		return
	}
	tag, err := c.db.Exec(r.Context(), `UPDATE products SET listing_status='PENDING_REVIEW',updated_at=now()
		WHERE id=$1 AND seller_owner_id=$2 AND listing_status IN ('DRAFT','REJECTED')`,
		r.PathValue("id"), seller.ID)
	if err != nil {
		httpx.Error(w, 500, "could not submit listing")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, 409, "listing is not eligible for review")
		return
	}
	httpx.JSON(w, 202, map[string]string{"id": r.PathValue("id"), "listingStatus": "PENDING_REVIEW"})
}

// sellerStock lets an approved seller read or set stock for a listing they own.
// Ownership is checked here (catalog owns listings); the quantity is stored by
// the inventory service through its internal API.
func (c *catalog) sellerStock(w http.ResponseWriter, r *http.Request) {
	seller, err := c.resolveSeller(r)
	if err != nil {
		httpx.Error(w, 403, err.Error())
		return
	}
	var ownerID, status string
	err = c.db.QueryRow(r.Context(), `SELECT seller_owner_id,listing_status FROM products WHERE id=$1`, r.PathValue("id")).Scan(&ownerID, &status)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && ownerID != seller.ID) {
		httpx.Error(w, 404, "listing not found")
		return
	}
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	if r.Method == http.MethodPut && status == "SUSPENDED" {
		httpx.Error(w, 409, "suspended listings cannot be restocked")
		return
	}
	inventoryURL, secret := os.Getenv("INVENTORY_URL"), os.Getenv("AUTH_GATEWAY_SECRET")
	if inventoryURL == "" || secret == "" {
		httpx.Error(w, 503, "inventory service is not configured")
		return
	}
	var body io.Reader
	if r.Method == http.MethodPut {
		var q struct {
			AvailableQuantity *int `json:"availableQuantity"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil || q.AvailableQuantity == nil ||
			*q.AvailableQuantity < 0 || *q.AvailableQuantity > 1_000_000 {
			httpx.Error(w, 400, "availableQuantity must be between 0 and 1000000")
			return
		}
		encoded, _ := json.Marshal(map[string]int{"availableQuantity": *q.AvailableQuantity})
		body = strings.NewReader(string(encoded))
	}
	request, err := http.NewRequestWithContext(r.Context(), r.Method,
		strings.TrimRight(inventoryURL, "/")+"/internal/stock/"+url.PathEscape(r.PathValue("id")), body)
	if err != nil {
		httpx.Error(w, 500, "could not prepare stock request")
		return
	}
	request.Header.Set("X-Gateway-Auth", secret)
	request.Header.Set("Content-Type", "application/json")
	response, err := internalHTTPClient.Do(request)
	if err != nil {
		httpx.Error(w, 503, "inventory service unavailable")
		return
	}
	defer response.Body.Close()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(response.StatusCode)
	_, _ = io.Copy(w, io.LimitReader(response.Body, 64*1024))
}

var internalHTTPClient = &http.Client{Timeout: 3 * time.Second}

func (c *catalog) pendingListings(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.CatalogModerate) {
		return
	}
	rows, err := c.db.Query(r.Context(), `SELECT id,sku,name,brand_name,description,details,source_url,price_minor,compare_at_price_minor,currency,merchant_id,merchant_name,merchant_type,category,image_urls,image_alts,estimated_delivery_min_business_days,estimated_delivery_max_business_days,published,listing_status
		FROM products WHERE listing_status='PENDING_REVIEW' ORDER BY updated_at`)
	if err != nil {
		httpx.Error(w, 500, "could not read pending listings")
		return
	}
	defer rows.Close()
	out := []product{}
	for rows.Next() {
		var p product
		if rows.Scan(&p.ID, &p.SKU, &p.Name, &p.BrandName, &p.Description, &p.Details, &p.SourceURL, &p.PriceMinor, &p.CompareAtPriceMinor, &p.Currency, &p.MerchantID, &p.MerchantName, &p.MerchantType, &p.Category, &p.ImageURLs, &p.ImageAlts, &p.EstimatedDeliveryMinBusinessDays, &p.EstimatedDeliveryMaxBusinessDays, &p.Published, &p.ListingStatus) != nil {
			httpx.Error(w, 500, "could not decode pending listing")
			return
		}
		out = append(out, p)
	}
	httpx.JSON(w, 200, out)
}

func (c *catalog) edit(w http.ResponseWriter, r *http.Request) {
	q, ok := decodeListingRequest(w, r)
	if !ok {
		return
	}
	seller, err := c.resolveSeller(r)
	if err != nil {
		httpx.Error(w, 403, err.Error())
		return
	}
	imageURLs, ok := normalizeProductImageURLs(q.ImageURLs, seller.ID)
	if !ok {
		httpx.Error(w, 400, "imageUrls must contain up to 12 HTTPS image URLs or photos uploaded by this shop")
		return
	}
	imageAlts, ok := normalizeImageAlts(q.ImageAlts, len(imageURLs))
	if !ok {
		httpx.Error(w, 400, "imageAlts must have at most one description of up to 150 characters per photo")
		return
	}
	tx, err := c.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	var ownerID, status string
	var wasPublished bool
	if tx.QueryRow(r.Context(), `SELECT seller_owner_id,listing_status,published FROM products WHERE id=$1 FOR UPDATE`,
		r.PathValue("id")).Scan(&ownerID, &status, &wasPublished) != nil {
		httpx.Error(w, 404, "listing not found")
		return
	}
	if reason, allowed := listingEditPolicy(ownerID, seller.ID, status); !allowed {
		if reason == "cross-seller" {
			httpx.Error(w, 403, "listing belongs to another seller")
		} else {
			httpx.Error(w, 409, "suspended listings cannot be edited")
		}
		return
	}
	_, err = tx.Exec(r.Context(), `UPDATE products SET sku=$2,name=$3,brand_name=$4,description=$5,price_minor=$6,currency=$7,
		category=$8,image_urls=$9,estimated_delivery_min_business_days=$10,estimated_delivery_max_business_days=$11,
		published=false,listing_status='PENDING_REVIEW',updated_at=now(),compare_at_price_minor=$12,
		tax_category=COALESCE(NULLIF($14,''),tax_category),image_alts=$15
		WHERE id=$1 AND seller_owner_id=$13`,
		r.PathValue("id"), strings.TrimSpace(q.SKU), strings.TrimSpace(q.Name), strings.TrimSpace(q.BrandName),
		strings.TrimSpace(q.Description), q.PriceMinor, strings.ToUpper(q.Currency),
		strings.TrimSpace(q.Category), imageURLs, q.EstimatedDeliveryMinBusinessDays,
		q.EstimatedDeliveryMaxBusinessDays, q.CompareAtPriceMinor, seller.ID, strings.ToUpper(strings.TrimSpace(q.TaxCategory)), nonNilStrings(imageAlts))
	if err != nil {
		httpx.Error(w, 500, "could not update listing")
		return
	}
	var p product
	if tx.QueryRow(r.Context(), `SELECT id,sku,name,brand_name,description,details,source_url,price_minor,compare_at_price_minor,currency,merchant_id,merchant_name,merchant_type,category,image_urls,image_alts,estimated_delivery_min_business_days,estimated_delivery_max_business_days,published,listing_status
		FROM products WHERE id=$1`, r.PathValue("id")).Scan(
		&p.ID, &p.SKU, &p.Name, &p.BrandName, &p.Description, &p.Details, &p.SourceURL, &p.PriceMinor, &p.CompareAtPriceMinor, &p.Currency,
		&p.MerchantID, &p.MerchantName, &p.MerchantType, &p.Category, &p.ImageURLs, &p.ImageAlts, &p.EstimatedDeliveryMinBusinessDays, &p.EstimatedDeliveryMaxBusinessDays, &p.Published, &p.ListingStatus) != nil {
		httpx.Error(w, 500, "could not read updated listing")
		return
	}
	if wasPublished {
		if err := queueUnpublished(r.Context(), tx, r.PathValue("id"), httpx.CorrelationID(r), ""); err != nil {
			httpx.Error(w, 500, "could not queue listing removal")
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not commit listing update")
		return
	}
	httpx.JSON(w, 200, p)
}

func moderationSourceStatus(target string) (string, bool) {
	switch target {
	case "REJECTED":
		return "PENDING_REVIEW", true
	case "SUSPENDED":
		return "PUBLISHED", true
	default:
		return "", false
	}
}

func moderationTransitionAllowed(current, target string) bool {
	source, ok := moderationSourceStatus(target)
	return ok && source == current
}

func queueUnpublished(ctx context.Context, tx pgx.Tx, productID, correlationID, causationID string) error {
	event := contracts.NewEvent(ctx, contracts.ProductUnpublished, "catalog", "product", productID,
		correlationID, causationID, contracts.ProductUnpublishedData{ProductID: productID}, time.Now().UTC())
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)`,
		event.ID, "commerce.catalog.v1", event.Key, payload, event.OccurredAt)
	return err
}

func (c *catalog) approveListing(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.CatalogModerate) {
		return
	}
	var sellerID string
	if c.db.QueryRow(r.Context(), "SELECT merchant_id FROM products WHERE id=$1 AND listing_status='PENDING_REVIEW'",
		r.PathValue("id")).Scan(&sellerID) != nil {
		httpx.Error(w, 404, "pending listing not found")
		return
	}
	if err := c.requireApprovedSeller(r, sellerID); err != nil {
		httpx.Error(w, 409, "seller must be approved before listing publication")
		return
	}
	tx, err := c.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	var p product
	err = tx.QueryRow(r.Context(), `UPDATE products SET published=true,listing_status='PUBLISHED',updated_at=now()
		WHERE id=$1 AND listing_status='PENDING_REVIEW'
		RETURNING id,sku,name,brand_name,description,details,source_url,price_minor,compare_at_price_minor,currency,merchant_id,merchant_name,merchant_type,category,image_urls,image_alts,estimated_delivery_min_business_days,estimated_delivery_max_business_days,published,listing_status`,
		r.PathValue("id")).Scan(&p.ID, &p.SKU, &p.Name, &p.BrandName, &p.Description, &p.Details, &p.SourceURL, &p.PriceMinor, &p.CompareAtPriceMinor, &p.Currency, &p.MerchantID,
		&p.MerchantName, &p.MerchantType, &p.Category, &p.ImageURLs, &p.ImageAlts, &p.EstimatedDeliveryMinBusinessDays, &p.EstimatedDeliveryMaxBusinessDays, &p.Published, &p.ListingStatus)
	if err != nil {
		httpx.Error(w, 404, "pending listing not found")
		return
	}
	if err := queuePublished(r.Context(), tx, p.ID, httpx.CorrelationID(r), ""); err != nil {
		httpx.Error(w, 500, "could not queue approved listing")
		return
	}
	if err := audit.Record(r.Context(), tx, r, "catalog", "listing.approve", "product", p.ID, ""); err != nil {
		httpx.Error(w, 503, "could not record the activity log")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not approve listing")
		return
	}
	httpx.JSON(w, 200, p)
}

// queuePublished announces a listing as it now stands (ProductPublished), so
// search, pricing and the storefront show it.
func queuePublished(ctx context.Context, tx pgx.Tx, productID, correlationID, causationID string) error {
	var p product
	var taxCategory string
	if err := tx.QueryRow(ctx, `SELECT id,sku,name,brand_name,description,details,source_url,price_minor,compare_at_price_minor,currency,
		merchant_id,merchant_name,merchant_type,category,image_urls,estimated_delivery_min_business_days,estimated_delivery_max_business_days,tax_category
		FROM products WHERE id=$1`, productID).Scan(&p.ID, &p.SKU, &p.Name, &p.BrandName, &p.Description, &p.Details, &p.SourceURL,
		&p.PriceMinor, &p.CompareAtPriceMinor, &p.Currency, &p.MerchantID, &p.MerchantName, &p.MerchantType, &p.Category, &p.ImageURLs,
		&p.EstimatedDeliveryMinBusinessDays, &p.EstimatedDeliveryMaxBusinessDays, &taxCategory); err != nil {
		return err
	}
	event := contracts.NewEvent(ctx, contracts.ProductPublished, "catalog", "product", p.ID, correlationID, causationID,
		contracts.ProductPublishedData{
			ProductID: p.ID, SKU: p.SKU, Name: p.Name, BrandName: p.BrandName, Description: p.Description,
			Details: p.Details, SourceURL: p.SourceURL, Category: p.Category, ImageURLs: p.ImageURLs, PriceMinor: p.PriceMinor,
			CompareAtPriceMinor:              p.CompareAtPriceMinor,
			EstimatedDeliveryMinBusinessDays: p.EstimatedDeliveryMinBusinessDays,
			EstimatedDeliveryMaxBusinessDays: p.EstimatedDeliveryMaxBusinessDays,
			Currency:                         p.Currency, MerchantID: p.MerchantID, MerchantName: p.MerchantName,
			MerchantType: p.MerchantType, TaxCategory: taxCategory,
		}, time.Now().UTC())
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)`,
		event.ID, "commerce.catalog.v1", event.Key, payload, event.OccurredAt)
	return err
}

func (c *catalog) requireApprovedSeller(r *http.Request, sellerID string) error {
	url := os.Getenv("SELLERS_URL")
	secret := os.Getenv("AUTH_GATEWAY_SECRET")
	if url == "" || secret == "" || sellerID == "" {
		return fmt.Errorf("seller resolution unavailable")
	}
	request, err := http.NewRequestWithContext(r.Context(), http.MethodGet,
		strings.TrimRight(url, "/")+"/internal/seller/resolve", nil)
	if err != nil {
		return err
	}
	request.Header.Set("X-Gateway-Auth", secret)
	request.Header.Set("X-Seller-ID", sellerID)
	response, err := (&http.Client{Timeout: 2 * time.Second}).Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("seller is not approved")
	}
	return nil
}

func (c *catalog) rejectListing(w http.ResponseWriter, r *http.Request) {
	c.moderate(w, r, "REJECTED")
}

func (c *catalog) suspendListing(w http.ResponseWriter, r *http.Request) {
	c.moderate(w, r, "SUSPENDED")
}

func (c *catalog) moderate(w http.ResponseWriter, r *http.Request, status string) {
	if !staff.Require(w, r, staff.CatalogModerate) {
		return
	}
	requiredStatus, allowedTarget := moderationSourceStatus(status)
	if !allowedTarget {
		httpx.Error(w, 400, "invalid moderation action")
		return
	}
	tx, err := c.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	tag, err := tx.Exec(r.Context(), `UPDATE products SET published=false,listing_status=$2,suspended_from_status=NULL,updated_at=now()
		WHERE id=$1 AND listing_status=$3`, r.PathValue("id"), status, requiredStatus)
	if err != nil {
		httpx.Error(w, 500, "could not moderate listing")
		return
	}
	if tag.RowsAffected() == 0 {
		httpx.Error(w, 409, "listing is not in a state eligible for this moderation action")
		return
	}
	if err := queueUnpublished(r.Context(), tx, r.PathValue("id"), httpx.CorrelationID(r), ""); err != nil {
		httpx.Error(w, 500, "could not queue listing removal")
		return
	}
	action := "listing.reject"
	if status == "SUSPENDED" {
		action = "listing.suspend"
	}
	if err := audit.Record(r.Context(), tx, r, "catalog", action, "product", r.PathValue("id"), ""); err != nil {
		httpx.Error(w, 503, "could not record the activity log")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not commit moderation")
		return
	}
	httpx.JSON(w, 200, map[string]string{"id": r.PathValue("id"), "listingStatus": status})
}

func consumeSellerEvents(ctx context.Context, c *catalog, brokers string) {
	err := eventbus.Consume(ctx, strings.Split(brokers, ","), "marketplace.sellers.v1",
		"catalog-seller-moderation-v1", c.handleSellerEvent)
	if err != nil {
		slog.Error("catalog seller moderation consumer stopped", "error", err)
	}
}

// handleSellerEvent takes a suspended shop's listings out of the shop window,
// remembering where each one stood, and puts them back when the shop is
// reinstated. Each event is applied once.
func (c *catalog) handleSellerEvent(ctx context.Context, raw []byte) error {
	var envelope contracts.Event[json.RawMessage]
	if json.Unmarshal(raw, &envelope) != nil || (envelope.Type != contracts.SellerSuspended && envelope.Type != contracts.SellerReinstated) {
		return nil
	}
	var event contracts.Event[contracts.SellerData]
	if json.Unmarshal(raw, &event) != nil {
		return nil
	}
	tx, err := c.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING`, event.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	if event.Type == contracts.SellerSuspended {
		err = suspendSellerListings(ctx, tx, event)
	} else {
		err = restoreSellerListings(ctx, tx, event)
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func suspendSellerListings(ctx context.Context, tx pgx.Tx, event contracts.Event[contracts.SellerData]) error {
	rows, err := tx.Query(ctx, `SELECT id,published FROM products WHERE merchant_id=$1
		AND listing_status IN ('PUBLISHED','PENDING_REVIEW','REJECTED','DRAFT') FOR UPDATE`, event.Data.SellerID)
	if err != nil {
		return err
	}
	type ownedListing struct {
		id        string
		published bool
	}
	listings := []ownedListing{}
	for rows.Next() {
		var listing ownedListing
		if err := rows.Scan(&listing.id, &listing.published); err != nil {
			rows.Close()
			return err
		}
		listings = append(listings, listing)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, listing := range listings {
		if _, err := tx.Exec(ctx, `UPDATE products SET suspended_from_status=listing_status,published=false,listing_status='SUSPENDED',
			updated_at=now() WHERE id=$1`, listing.id); err != nil {
			return err
		}
		if listing.published {
			if err := queueUnpublished(ctx, tx, listing.id, event.CorrelationID, event.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func restoreSellerListings(ctx context.Context, tx pgx.Tx, event contracts.Event[contracts.SellerData]) error {
	rows, err := tx.Query(ctx, `UPDATE products SET listing_status=suspended_from_status,published=(suspended_from_status='PUBLISHED'),
		suspended_from_status=NULL,updated_at=now()
		WHERE merchant_id=$1 AND listing_status='SUSPENDED' AND suspended_from_status IS NOT NULL
		RETURNING id,listing_status`, event.Data.SellerID)
	if err != nil {
		return err
	}
	republished := []string{}
	for rows.Next() {
		var id, status string
		if err := rows.Scan(&id, &status); err != nil {
			rows.Close()
			return err
		}
		if status == "PUBLISHED" {
			republished = append(republished, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range republished {
		if err := queuePublished(ctx, tx, id, event.CorrelationID, event.ID); err != nil {
			return err
		}
	}
	return nil
}
func relay(ctx context.Context, db *pgxpool.Pool, brokers string) {
	eventbus.RunOutboxRelay(ctx, db, strings.Split(brokers, ","))
}
