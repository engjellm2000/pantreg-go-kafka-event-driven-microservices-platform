package main

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/dbx"
	"github.com/shopclass/commerce/platform/eventbus"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/migrate"
	"github.com/shopclass/commerce/platform/principal"
)

//go:embed migrations/*.sql
var migrations embed.FS

type searchResult struct {
	ID           string   `json:"id"`
	SKU          string   `json:"sku"`
	Name         string   `json:"name"`
	BrandName    string   `json:"brandName,omitempty"`
	Category     string   `json:"category"`
	PriceMinor   int64    `json:"priceMinor"`
	Currency     string   `json:"currency"`
	MerchantID   string   `json:"merchantId"`
	MerchantName string   `json:"merchantName"`
	MerchantType string   `json:"merchantType"`
	ImageURLs    []string `json:"imageUrls,omitempty"`
	// Card fields: everything a product card shows comes from the index.
	CompareAtPriceMinor              *int64 `json:"compareAtPriceMinor,omitempty"`
	EstimatedDeliveryMinBusinessDays *int   `json:"estimatedDeliveryMinBusinessDays,omitempty"`
	EstimatedDeliveryMaxBusinessDays *int   `json:"estimatedDeliveryMaxBusinessDays,omitempty"`
}

type service struct {
	db    *pgxpool.Pool
	cache *responseCache
	vocab vocabularyCache
}

type searchOptions struct {
	query        string
	category     string
	brandName    string
	merchantID   string
	merchantType string
	currency     string
	minPrice     *int64
	maxPrice     *int64
	onSale       bool
	sort         string
	limit        int
	offset       int
	// relaxed: the query found nothing as typed, so any of its words, or text
	// merely similar to it, is enough (see search).
	relaxed bool
}

type searchCursor struct {
	Version        int       `json:"v"`
	Scope          string    `json:"s"`
	Sort           string    `json:"o"`
	ProductID      string    `json:"i"`
	UpdatedAt      time.Time `json:"u,omitempty"`
	PriceMinor     int64     `json:"p,omitempty"`
	Name           string    `json:"n,omitempty"`
	RelevanceStage int       `json:"r,omitempty"`
	TextRank       float64   `json:"t,omitempty"`
	SimilarityRank float64   `json:"m,omitempty"`
	DiscountBps    int64     `json:"d,omitempty"`
	LegacyOffset   int       `json:"-"`
	Legacy         bool      `json:"-"`
}

type searchRow struct {
	result searchResult
	cursor searchCursor
}

type searchFacet struct {
	Value string `json:"value"`
	Count int64  `json:"count"`
}

type merchantFacet struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int64  `json:"count"`
}

type searchFacets struct {
	Categories   []searchFacet   `json:"categories"`
	Brands       []searchFacet   `json:"brands"`
	MerchantType []searchFacet   `json:"merchantTypes"`
	Merchants    []merchantFacet `json:"merchants"`
	Currencies   []searchFacet   `json:"currencies"`
	// OnSale counts the results on offer, ignoring the on-offer filter itself,
	// so the storefront offers that filter only when it leads somewhere.
	OnSale int64 `json:"onSale"`
	// PriceRange is the cheapest and dearest result, ignoring the price filter
	// itself, so the storefront can show shoppers what range to type into.
	PriceRange *priceRange `json:"priceRange,omitempty"`
}

type priceRange struct {
	MinMinor int64 `json:"minMinor"`
	MaxMinor int64 `json:"maxMinor"`
}

const (
	defaultSearchLimit = 24
	maxSearchLimit     = 100
	maxSearchOffset    = 1_000_000
)

func main() {
	httpx.RefuseDevelopmentSecrets()
	ctx, stop := httpx.NewSignalContext()
	defer stop()
	db := connect(ctx)
	defer db.Close()
	if err := migrate.Apply(ctx, db, migrations, "migrations"); err != nil {
		log.Fatal(err)
	}
	s := &service{db: db, cache: newResponseCache(searchCacheTTL(), 10_000)}
	brokers := strings.Split(required("KAFKA_BOOTSTRAP_SERVERS"), ",")
	go consume(ctx, s, brokers)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, r *http.Request) { httpx.JSON(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", s.health)
	mux.HandleFunc("GET /v1/search", s.cache.Wrap(s.search))
	mux.HandleFunc("GET /v1/search/suggestions", s.cache.Wrap(s.suggestions))
	if err := httpx.Serve(ctx, httpx.NewServer(":8095", httpx.Correlation(principal.Protect(httpx.WithPoolMetrics(mux, os.Getenv("METRICS_TOKEN"), db))))); err != nil {
		log.Fatal(err)
	}
}

func required(key string) string {
	value := os.Getenv(key)
	if value == "" {
		log.Fatalf("%s is required", key)
	}
	return value
}

func connect(ctx context.Context) *pgxpool.Pool {
	pool, err := dbx.NewPool(ctx, required("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	for deadline := time.Now().Add(45 * time.Second); time.Now().Before(deadline); time.Sleep(time.Second) {
		if dbx.Ping(ctx, pool) == nil {
			return pool
		}
	}
	pool.Close()
	log.Fatal("search database is unavailable")
	return nil
}

func (s *service) health(w http.ResponseWriter, r *http.Request) {
	if dbx.Ping(r.Context(), s.db) != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "ok"})
}

func (s *service) search(w http.ResponseWriter, r *http.Request) {
	options, err := parseSearchOptions(r.URL.Query())
	if err != nil {
		httpx.Error(w, 400, err.Error())
		return
	}
	includeMetadata, err := parseSearchMetadata(r.URL.Query())
	if err != nil {
		httpx.Error(w, 400, err.Error())
		return
	}
	// A misspelt word is replaced by the closest catalogue word; the response
	// says so (correctedQuery).
	typedQuery := options.query
	if options.query != "" {
		if corrected, ok := correctQuery(options.query, s.vocabulary(r.Context())); ok {
			options.query = corrected
		}
	}
	cursorValue := strings.TrimSpace(r.URL.Query().Get("cursor"))
	if cursorValue == "" {
		cursorValue = r.Header.Get("Cursor")
	}
	var cursor *searchCursor
	if cursorValue != "" {
		cursor, err = parseSearchCursor(cursorValue, options)
		if err != nil && options.query != "" {
			// The next page of a relaxed search (below) carries a relaxed scope.
			relaxed := options
			relaxed.relaxed = true
			if cursor, err = parseSearchCursor(cursorValue, relaxed); err == nil {
				options = relaxed
			}
		}
		if err != nil {
			httpx.Error(w, 400, "invalid pagination cursor")
			return
		}
		if cursor.Legacy {
			options.offset = cursor.LegacyOffset
			cursor = nil
		}
	}

	var total int64
	facets := searchFacets{}
	results := []searchRow{}
	// When the query finds nothing as typed, it is searched once more relaxed
	// (any of its words, or similar text), so the shopper sees close matches
	// instead of an empty page; the response says so (relaxed).
	for attempt := 0; ; attempt++ {
		where, args, queryArg, patternArg, tsqueryArg := buildSearchWhere(options, false)
		if includeMetadata {
			if err := s.db.QueryRow(r.Context(), `SELECT COUNT(*) FROM search_products`+where, args...).Scan(&total); err != nil {
				httpx.Error(w, 500, "could not count search results")
				return
			}
			facets, err = s.facets(r.Context(), options)
			if err != nil {
				httpx.Error(w, 500, "could not load search filters")
				return
			}
		}

		rankedColumns := "product_id,sku,name,brand_name,category,price_minor,currency,merchant_id,merchant_name,merchant_type,image_urls,compare_at_price_minor,estimated_delivery_min_business_days,estimated_delivery_max_business_days,updated_at"
		if options.sort == "name-asc" {
			rankedColumns += ",lower(name) AS normalized_name"
		}
		if options.sort == "discount" {
			rankedColumns += "," + discountBpsColumn
		}
		if options.sort == "relevance" && options.query != "" {
			query := "$" + strconv.Itoa(queryArg)
			pattern := "$" + strconv.Itoa(patternArg)
			tsquery := "to_tsquery('simple',$" + strconv.Itoa(tsqueryArg) + ")"
			rankedColumns += `,CASE WHEN lower(name)=` + query + ` THEN 0
			WHEN lower(name) LIKE ` + pattern + ` || '%' ESCAPE '\' THEN 1
			WHEN search_vector @@ ` + tsquery + ` THEN 2`
			if tokenCondition := searchTokenCondition(options.query, 4+searchFilterCount(options)); tokenCondition != "" {
				rankedColumns += ` WHEN ` + tokenCondition + ` THEN 3 ELSE 4`
			} else {
				rankedColumns += ` ELSE 3`
			}
			rankedColumns += ` END AS relevance_stage,
			ts_rank(search_vector,` + tsquery + `) AS text_rank,
			GREATEST(similarity(lower(name),` + query + `),word_similarity(` + query + `,search_folded)) AS similarity_rank`
		}

		cursorWhere := ""
		if cursor != nil {
			cursorWhere, args = buildSearchCursorWhere(cursor, options, args)
		}
		args = append(args, options.limit+1)
		limitArg := len(args)
		offsetClause := ""
		if cursor == nil && options.offset > 0 {
			args = append(args, options.offset)
			offsetClause = ` OFFSET $` + strconv.Itoa(len(args))
		}
		sqlText := `WITH ranked AS (SELECT ` + rankedColumns + ` FROM search_products` + where + `)
		SELECT product_id,sku,name,brand_name,category,price_minor,currency,merchant_id,merchant_name,merchant_type,image_urls,compare_at_price_minor,estimated_delivery_min_business_days,estimated_delivery_max_business_days,updated_at`
		if options.sort == "name-asc" {
			sqlText += ",normalized_name"
		}
		if options.sort == "discount" {
			sqlText += ",discount_bps"
		}
		if options.sort == "relevance" && options.query != "" {
			sqlText += ",relevance_stage,text_rank,similarity_rank"
		}
		sqlText += ` FROM ranked` + cursorWhere + ` ORDER BY ` + searchOrder(options) +
			` LIMIT $` + strconv.Itoa(limitArg) + offsetClause
		rows, err := s.db.Query(r.Context(), sqlText, args...)
		if err != nil {
			httpx.Error(w, 500, "could not query search index")
			return
		}
		defer rows.Close()
		results = []searchRow{}
		for rows.Next() {
			var row searchRow
			scanTargets := []any{&row.result.ID, &row.result.SKU, &row.result.Name, &row.result.BrandName,
				&row.result.Category,
				&row.result.PriceMinor, &row.result.Currency, &row.result.MerchantID, &row.result.MerchantName,
				&row.result.MerchantType, &row.result.ImageURLs, &row.result.CompareAtPriceMinor,
				&row.result.EstimatedDeliveryMinBusinessDays, &row.result.EstimatedDeliveryMaxBusinessDays, &row.cursor.UpdatedAt}
			if options.sort == "name-asc" {
				scanTargets = append(scanTargets, &row.cursor.Name)
			}
			if options.sort == "discount" {
				scanTargets = append(scanTargets, &row.cursor.DiscountBps)
			}
			if options.sort == "relevance" && options.query != "" {
				scanTargets = append(scanTargets, &row.cursor.RelevanceStage, &row.cursor.TextRank, &row.cursor.SimilarityRank)
			}
			if rows.Scan(scanTargets...) != nil {
				httpx.Error(w, 500, "could not decode search result")
				return
			}
			row.cursor.Version = 1
			row.cursor.Scope = searchCursorScope(options)
			row.cursor.Sort = options.sort
			row.cursor.ProductID = row.result.ID
			row.cursor.PriceMinor = row.result.PriceMinor
			results = append(results, row)
		}
		if err := rows.Err(); err != nil {
			httpx.Error(w, 500, "could not read search results")
			return
		}
		rows.Close()
		if len(results) > 0 || options.relaxed || options.query == "" || cursor != nil || options.offset > 0 {
			break
		}
		options.relaxed = true
	}
	hasMore := len(results) > options.limit
	if hasMore {
		results = results[:options.limit]
		nextCursor, err := encodeSearchCursor(results[len(results)-1].cursor)
		if err != nil {
			httpx.Error(w, 500, "could not encode search cursor")
			return
		}
		w.Header().Set("X-Next-Cursor", nextCursor)
	}
	items := make([]searchResult, len(results))
	for i := range results {
		items[i] = results[i].result
	}
	response := map[string]any{
		"query": typedQuery, "items": items, "count": len(items),
		"limit": options.limit, "offset": options.offset,
	}
	if options.query != foldSearchText(typedQuery) && options.query != typedQuery {
		response["correctedQuery"] = options.query
	}
	if options.relaxed {
		response["relaxed"] = true
	}
	if includeMetadata {
		response["total"] = total
		response["facets"] = facets
	}
	httpx.JSON(w, 200, response)
}

func (s *service) suggestions(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(query)) < 2 || len([]rune(query)) > 120 {
		httpx.Error(w, 400, "query must contain between 2 and 120 characters")
		return
	}
	options := searchOptions{query: query}
	if corrected, ok := correctQuery(query, s.vocabulary(r.Context())); ok {
		options.query = corrected
	}
	results := []searchResult{}
	for {
		where, args, queryArg, _, tsqueryArg := buildSearchWhere(options, true)
		q, tsquery := "$"+strconv.Itoa(queryArg), "to_tsquery('simple',$"+strconv.Itoa(tsqueryArg)+")"
		rows, err := s.db.Query(r.Context(), `SELECT product_id,sku,name,brand_name,category,price_minor,currency,
			merchant_id,merchant_name,merchant_type,image_urls,compare_at_price_minor,
			estimated_delivery_min_business_days,estimated_delivery_max_business_days
			FROM search_products`+where+`
			ORDER BY CASE WHEN lower(name)=`+q+` THEN 0
				WHEN search_vector @@ `+tsquery+` THEN 1
				ELSE 2 END,
				GREATEST(similarity(lower(name),`+q+`),word_similarity(`+q+`,search_folded)) DESC,
				updated_at DESC, product_id
			LIMIT 6`, args...)
		if err != nil {
			httpx.Error(w, 500, "could not query search suggestions")
			return
		}
		for rows.Next() {
			var result searchResult
			if err := rows.Scan(&result.ID, &result.SKU, &result.Name, &result.BrandName, &result.Category, &result.PriceMinor,
				&result.Currency, &result.MerchantID, &result.MerchantName, &result.MerchantType, &result.ImageURLs,
				&result.CompareAtPriceMinor, &result.EstimatedDeliveryMinBusinessDays, &result.EstimatedDeliveryMaxBusinessDays); err != nil {
				rows.Close()
				httpx.Error(w, 500, "could not decode search suggestion")
				return
			}
			results = append(results, result)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			httpx.Error(w, 500, "could not read search suggestions")
			return
		}
		if len(results) > 0 || options.relaxed {
			break
		}
		options.relaxed = true
	}
	response := map[string]any{"query": query, "items": results}
	if options.query != foldSearchText(query) && options.query != query {
		response["correctedQuery"] = options.query
	}
	httpx.JSON(w, 200, response)
}

func encodeSearchCursor(cursor searchCursor) (string, error) {
	payload, err := json.Marshal(cursor)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(payload), nil
}

func parseSearchCursor(cursor string, options searchOptions) (*searchCursor, error) {
	cursor = strings.TrimSpace(cursor)
	if cursor == "" {
		return nil, nil
	}
	payload, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, err
	}
	legacyOffset, legacyErr := strconv.Atoi(string(payload))
	if legacyErr == nil {
		if legacyOffset < 0 || legacyOffset > maxSearchOffset {
			return nil, fmt.Errorf("invalid search cursor")
		}
		return &searchCursor{LegacyOffset: legacyOffset, Legacy: true}, nil
	}
	var parsed searchCursor
	if err := json.Unmarshal(payload, &parsed); err != nil ||
		parsed.Version != 1 || parsed.ProductID == "" ||
		parsed.Sort != options.sort || parsed.Scope != searchCursorScope(options) ||
		!validCursorSortKeys(parsed, options) {
		return nil, fmt.Errorf("invalid search cursor")
	}
	return &parsed, nil
}

func validCursorSortKeys(cursor searchCursor, options searchOptions) bool {
	switch {
	case options.sort == "relevance" && options.query != "":
		return cursor.RelevanceStage >= 0 && cursor.RelevanceStage <= 3 &&
			!math.IsNaN(cursor.TextRank) && !math.IsInf(cursor.TextRank, 0) &&
			!math.IsNaN(cursor.SimilarityRank) && !math.IsInf(cursor.SimilarityRank, 0)
	case options.sort == "price-asc" || options.sort == "price-desc":
		return cursor.PriceMinor >= 0
	case options.sort == "name-asc":
		return true
	case options.sort == "discount":
		return cursor.DiscountBps >= 0 && cursor.DiscountBps <= 10000
	default:
		return !cursor.UpdatedAt.IsZero()
	}
}

func searchCursorScope(options searchOptions) string {
	scope, _ := json.Marshal(struct {
		Query        string `json:"q"`
		Category     string `json:"c"`
		BrandName    string `json:"b,omitempty"`
		MerchantID   string `json:"m"`
		MerchantType string `json:"t"`
		Currency     string `json:"u"`
		MinPrice     *int64 `json:"l"`
		MaxPrice     *int64 `json:"h"`
		OnSale       bool   `json:"d,omitempty"`
		Sort         string `json:"o"`
		Relaxed      bool   `json:"r,omitempty"`
	}{
		Query: options.query, Category: options.category, BrandName: options.brandName, MerchantID: options.merchantID,
		MerchantType: options.merchantType, Currency: options.currency, MinPrice: options.minPrice,
		MaxPrice: options.maxPrice, OnSale: options.onSale, Sort: options.sort, Relaxed: options.relaxed,
	})
	sum := sha256.Sum256(scope)
	return hex.EncodeToString(sum[:])
}

func buildSearchCursorWhere(cursor *searchCursor, options searchOptions, args []any) (string, []any) {
	type sortKey struct {
		column    string
		direction string
		value     any
	}
	keys := []sortKey{}
	switch {
	case options.sort == "relevance" && options.query != "":
		keys = append(keys,
			sortKey{"relevance_stage", "ASC", cursor.RelevanceStage},
			sortKey{"text_rank", "DESC", cursor.TextRank},
			sortKey{"similarity_rank", "DESC", cursor.SimilarityRank},
			sortKey{"updated_at", "DESC", cursor.UpdatedAt},
			sortKey{"product_id", "ASC", cursor.ProductID})
	case options.sort == "price-asc":
		keys = append(keys, sortKey{"price_minor", "ASC", cursor.PriceMinor}, sortKey{"product_id", "ASC", cursor.ProductID})
	case options.sort == "price-desc":
		keys = append(keys, sortKey{"price_minor", "DESC", cursor.PriceMinor}, sortKey{"product_id", "ASC", cursor.ProductID})
	case options.sort == "name-asc":
		keys = append(keys, sortKey{"normalized_name", "ASC", cursor.Name}, sortKey{"product_id", "ASC", cursor.ProductID})
	case options.sort == "discount":
		keys = append(keys, sortKey{"discount_bps", "DESC", cursor.DiscountBps}, sortKey{"product_id", "ASC", cursor.ProductID})
	default:
		keys = append(keys, sortKey{"updated_at", "DESC", cursor.UpdatedAt}, sortKey{"product_id", "ASC", cursor.ProductID})
	}

	placeholders := make([]string, len(keys))
	for i, key := range keys {
		args = append(args, key.value)
		placeholders[i] = "$" + strconv.Itoa(len(args))
	}
	parts := make([]string, len(keys))
	for i, key := range keys {
		comparison := ">"
		if key.direction == "DESC" {
			comparison = "<"
		}
		terms := make([]string, 0, i+1)
		for prefix := 0; prefix < i; prefix++ {
			terms = append(terms, keys[prefix].column+" = "+placeholders[prefix])
		}
		terms = append(terms, key.column+" "+comparison+" "+placeholders[i])
		parts[i] = "(" + strings.Join(terms, " AND ") + ")"
	}
	return " WHERE " + strings.Join(parts, " OR "), args
}

func parseSearchOptions(values url.Values) (searchOptions, error) {
	options := searchOptions{
		query: strings.TrimSpace(values.Get("q")),
		sort:  values.Get("sort"),
		limit: defaultSearchLimit,
	}
	if len([]rune(options.query)) > 120 {
		return options, fmt.Errorf("query cannot exceed 120 characters")
	}
	if options.sort == "" {
		options.sort = "relevance"
	}
	switch options.sort {
	case "relevance", "newest", "price-asc", "price-desc", "name-asc", "discount":
	default:
		return options, fmt.Errorf("unsupported sort order")
	}

	switch values.Get("onSale") {
	case "", "0", "false":
	case "1", "true":
		options.onSale = true
	default:
		return options, fmt.Errorf("onSale must be 1 or 0")
	}
	options.category = strings.TrimSpace(values.Get("category"))
	options.brandName = strings.TrimSpace(values.Get("brand"))
	if len([]rune(options.brandName)) > 120 {
		return options, fmt.Errorf("brand cannot exceed 120 characters")
	}
	options.merchantID = strings.TrimSpace(values.Get("merchantId"))
	if options.merchantID == "" {
		options.merchantID = strings.TrimSpace(values.Get("merchant"))
	}
	options.merchantType = strings.ToUpper(strings.TrimSpace(values.Get("merchantType")))
	if options.merchantType != "" && options.merchantType != "OWN" && options.merchantType != "PARTNER" {
		return options, fmt.Errorf("merchantType must be OWN or PARTNER")
	}
	options.currency = strings.ToUpper(strings.TrimSpace(values.Get("currency")))
	if options.currency != "" && (len(options.currency) != 3 ||
		options.currency[0] < 'A' || options.currency[0] > 'Z' ||
		options.currency[1] < 'A' || options.currency[1] > 'Z' ||
		options.currency[2] < 'A' || options.currency[2] > 'Z') {
		return options, fmt.Errorf("currency must be a three-letter code")
	}

	var err error
	if options.limit, err = parseBoundedInt(values, "limit", defaultSearchLimit, 1, maxSearchLimit); err != nil {
		return options, err
	}
	if options.offset, err = parseBoundedInt(values, "offset", 0, 0, maxSearchOffset); err != nil {
		return options, err
	}
	if options.minPrice, err = parseOptionalPrice(values, "minPrice"); err != nil {
		return options, err
	}
	if options.maxPrice, err = parseOptionalPrice(values, "maxPrice"); err != nil {
		return options, err
	}
	if options.minPrice != nil && options.maxPrice != nil && *options.minPrice > *options.maxPrice {
		return options, fmt.Errorf("minPrice cannot exceed maxPrice")
	}
	if options.currency == "" && (options.minPrice != nil || options.maxPrice != nil ||
		options.sort == "price-asc" || options.sort == "price-desc") {
		return options, fmt.Errorf("currency is required for price filters and price sorting")
	}
	return options, nil
}

func parseSearchMetadata(values url.Values) (bool, error) {
	raw := values.Get("includeMetadata")
	if raw == "" {
		return true, nil
	}
	include, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("includeMetadata must be a boolean")
	}
	return include, nil
}

func parseBoundedInt(values url.Values, key string, fallback, min, max int) (int, error) {
	raw := values.Get(key)
	if raw == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil || parsed < min || parsed > max {
		return 0, fmt.Errorf("%s must be between %d and %d", key, min, max)
	}
	return parsed, nil
}

func parseOptionalPrice(values url.Values, key string) (*int64, error) {
	raw := values.Get(key)
	if raw == "" {
		return nil, nil
	}
	parsed, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || parsed < 0 {
		return nil, fmt.Errorf("%s must be a non-negative integer", key)
	}
	return &parsed, nil
}

// buildSearchWhere returns the WHERE clause, its arguments and the argument
// numbers of the folded query, its LIKE pattern and its to_tsquery text.
// A product matches the query when its words match (prefixes and synonyms
// included, see searchTSQuery), its text contains the query, or the query is
// close to a word of it (pg_trgm word similarity, at least 0.6); relaxed, any
// word is enough and similarity from 0.3.
func buildSearchWhere(options searchOptions, queryOnly bool) (string, []any, int, int, int) {
	conditions := []string{"1=1"}
	args := []any{}
	queryArg, patternArg, tsqueryArg := 0, 0, 0
	if options.query != "" {
		folded := foldSearchText(options.query)
		args = append(args, folded)
		queryArg = len(args)
		args = append(args, escapeLike(folded))
		patternArg = len(args)
		args = append(args, searchTSQuery(options.query, options.relaxed))
		tsqueryArg = len(args)
		q, pattern, tsquery := "$"+strconv.Itoa(queryArg), "$"+strconv.Itoa(patternArg), "$"+strconv.Itoa(tsqueryArg)
		condition := `((` + tsquery + `<>'' AND search_vector @@ to_tsquery('simple',` + tsquery + `))` +
			` OR search_folded LIKE '%' || ` + pattern + ` || '%' ESCAPE '\' OR ` + q + ` <% search_folded`
		if options.relaxed {
			condition += ` OR word_similarity(` + q + `,search_folded) >= 0.3`
		}
		conditions = append(conditions, condition+`)`)
	}
	// Like the text query, "on offer" scopes every facet, categories included:
	// the offers page lists only categories that have offers.
	if options.onSale {
		conditions = append(conditions, onSaleCondition)
	}
	if !queryOnly {
		if options.category != "" {
			args = append(args, options.category)
			placeholder := `$` + strconv.Itoa(len(args))
			conditions = append(conditions, `(category=`+placeholder+` OR starts_with(category,`+placeholder+` || ' > '))`)
		}
		if options.brandName != "" {
			args = append(args, options.brandName)
			conditions = append(conditions, `lower(brand_name)=lower($`+strconv.Itoa(len(args))+`)`)
		}
		if options.merchantID != "" {
			args = append(args, options.merchantID)
			conditions = append(conditions, `merchant_id=$`+strconv.Itoa(len(args)))
		}
		if options.merchantType != "" {
			args = append(args, options.merchantType)
			conditions = append(conditions, `merchant_type=$`+strconv.Itoa(len(args)))
		}
		if options.currency != "" {
			args = append(args, options.currency)
			conditions = append(conditions, `currency=$`+strconv.Itoa(len(args)))
		}
		if options.minPrice != nil {
			args = append(args, *options.minPrice)
			conditions = append(conditions, `price_minor >= $`+strconv.Itoa(len(args)))
		}
		if options.maxPrice != nil {
			args = append(args, *options.maxPrice)
			conditions = append(conditions, `price_minor <= $`+strconv.Itoa(len(args)))
		}
	}
	if options.query != "" {
		tokenCondition, tokenArgs := searchTokenConditions(options.query, len(args)+1)
		if tokenCondition != "" {
			conditions[1] = strings.TrimSuffix(conditions[1], ")") + ` OR ` + tokenCondition + `)`
			args = append(args, tokenArgs...)
		}
	}
	return ` WHERE ` + strings.Join(conditions, " AND "), args, queryArg, patternArg, tsqueryArg
}

func searchTokenConditions(query string, firstArg int) (string, []any) {
	tokens := strings.Fields(query)
	if len(tokens) < 2 {
		return "", nil
	}

	conditions := make([]string, 0, len(tokens))
	args := make([]any, 0, len(tokens))
	seen := make(map[string]struct{}, len(tokens))
	for _, token := range tokens {
		if len([]rune(token)) < 3 {
			continue
		}
		normalized := foldSearchText(token)
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		args = append(args, escapeLike(normalized))
		conditions = append(conditions, `search_folded LIKE '%' || $`+
			strconv.Itoa(firstArg+len(args)-1)+` || '%' ESCAPE '\'`)
	}
	if len(conditions) == 0 {
		return "", nil
	}
	return `(` + strings.Join(conditions, " OR ") + `)`, args
}

func searchTokenCondition(query string, firstArg int) string {
	condition, _ := searchTokenConditions(query, firstArg)
	return condition
}

func searchFilterCount(options searchOptions) int {
	count := 0
	for _, present := range []bool{
		options.category != "",
		options.brandName != "",
		options.merchantID != "",
		options.merchantType != "",
		options.currency != "",
		options.minPrice != nil,
		options.maxPrice != nil,
	} {
		if present {
			count++
		}
	}
	return count
}

func searchOrder(options searchOptions) string {
	switch options.sort {
	case "newest":
		return "updated_at DESC, product_id ASC"
	case "price-asc":
		return "price_minor ASC, product_id ASC"
	case "price-desc":
		return "price_minor DESC, product_id ASC"
	case "name-asc":
		return "normalized_name ASC, product_id ASC"
	case "discount":
		return "discount_bps DESC, product_id ASC"
	}
	if options.query == "" {
		return "updated_at DESC, product_id ASC"
	}
	return "relevance_stage ASC, text_rank DESC, similarity_rank DESC, updated_at DESC, product_id ASC"
}

// A listing is on offer when its price before the offer is higher than today's.
const onSaleCondition = "compare_at_price_minor > price_minor"

// The discount in hundredths of a percent (2500 = 25%), 0 when not on offer.
const discountBpsColumn = `CASE WHEN compare_at_price_minor > price_minor
	THEN (compare_at_price_minor - price_minor) * 10000 / compare_at_price_minor ELSE 0 END AS discount_bps`

func escapeLike(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `%`, `\%`)
	return strings.ReplaceAll(value, `_`, `\_`)
}

// facets counts values per facet group. The category facet drives tree
// navigation, so it counts across the text query only. The other groups are
// disjunctive: each applies every active filter except its own, so a brand
// facet inside "Teknologji" lists only brands that exist there, and picking
// one never leads to an empty page while sibling choices stay visible.
func (s *service) facets(ctx context.Context, options searchOptions) (searchFacets, error) {
	facets := searchFacets{
		Categories:   []searchFacet{},
		Brands:       []searchFacet{},
		MerchantType: []searchFacet{},
		Merchants:    []merchantFacet{},
		Currencies:   []searchFacet{},
	}
	without := func(clear func(*searchOptions)) searchOptions {
		scoped := options
		clear(&scoped)
		return scoped
	}
	groups := []struct {
		options   searchOptions
		queryOnly bool
		value     string
		label     string
		extra     string
		collect   func(value, label string, count int64)
	}{
		{options, true, "category", "''", "", func(value, _ string, count int64) {
			facets.Categories = append(facets.Categories, searchFacet{Value: value, Count: count})
		}},
		{without(func(o *searchOptions) { o.brandName = "" }), false, "brand_name", "''", " AND brand_name <> ''",
			func(value, _ string, count int64) {
				facets.Brands = append(facets.Brands, searchFacet{Value: value, Count: count})
			}},
		{without(func(o *searchOptions) { o.merchantType = "" }), false, "merchant_type", "''", "",
			func(value, _ string, count int64) {
				facets.MerchantType = append(facets.MerchantType, searchFacet{Value: value, Count: count})
			}},
		{without(func(o *searchOptions) { o.currency = "" }), false, "currency::text", "''", "",
			func(value, _ string, count int64) {
				facets.Currencies = append(facets.Currencies, searchFacet{Value: value, Count: count})
			}},
		{without(func(o *searchOptions) { o.merchantID = "" }), false, "merchant_id", "merchant_name", "",
			func(value, label string, count int64) {
				facets.Merchants = append(facets.Merchants, merchantFacet{ID: value, Name: label, Count: count})
			}},
	}
	for _, group := range groups {
		where, args, _, _, _ := buildSearchWhere(group.options, group.queryOnly)
		rows, err := s.db.Query(ctx, `SELECT `+group.value+`,`+group.label+`,COUNT(*) FROM search_products`+
			where+group.extra+` GROUP BY 1,2 ORDER BY 1,2`, args...)
		if err != nil {
			return searchFacets{}, err
		}
		for rows.Next() {
			var value, label string
			var count int64
			if err := rows.Scan(&value, &label, &count); err != nil {
				rows.Close()
				return searchFacets{}, err
			}
			group.collect(value, label, count)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return searchFacets{}, err
		}
	}
	priceWhere, priceArgs, _, _, _ := buildSearchWhere(without(func(o *searchOptions) { o.minPrice, o.maxPrice = nil, nil }), false)
	var minPrice, maxPrice *int64
	if err := s.db.QueryRow(ctx, `SELECT MIN(price_minor),MAX(price_minor) FROM search_products`+priceWhere,
		priceArgs...).Scan(&minPrice, &maxPrice); err != nil {
		return searchFacets{}, err
	}
	if minPrice != nil && maxPrice != nil {
		facets.PriceRange = &priceRange{MinMinor: *minPrice, MaxMinor: *maxPrice}
	}
	onSaleWhere, onSaleArgs, _, _, _ := buildSearchWhere(without(func(o *searchOptions) { o.onSale = false }), false)
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM search_products`+onSaleWhere+` AND `+onSaleCondition,
		onSaleArgs...).Scan(&facets.OnSale); err != nil {
		return searchFacets{}, err
	}
	return facets, nil
}

func consume(ctx context.Context, s *service, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.catalog.v1", "search-catalog-v1",
		func(ctx context.Context, raw []byte) error {
			var envelope contracts.Event[json.RawMessage]
			if json.Unmarshal(raw, &envelope) != nil {
				return eventbus.Permanent(fmt.Errorf("decode catalog event envelope"))
			}
			if envelope.Type == contracts.ProductUnpublished {
				var removed contracts.Event[contracts.ProductUnpublishedData]
				if err := json.Unmarshal(raw, &removed); err != nil {
					return err
				}
				if removed.Data.ProductID == "" {
					return eventbus.Permanent(fmt.Errorf("unpublished product ID is required"))
				}
				tx, err := s.db.Begin(ctx)
				if err != nil {
					return err
				}
				defer tx.Rollback(ctx)
				tag, err := tx.Exec(ctx, `INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING`, removed.ID)
				if err != nil {
					return err
				}
				if tag.RowsAffected() == 0 {
					return tx.Commit(ctx)
				}
				if _, err := tx.Exec(ctx, "DELETE FROM search_products WHERE product_id=$1", removed.Data.ProductID); err != nil {
					return err
				}
				if err := tx.Commit(ctx); err != nil {
					return err
				}
				s.cache.Invalidate()
				return nil
			}
			var event contracts.Event[contracts.ProductPublishedData]
			if json.Unmarshal(raw, &event) != nil || event.Type != contracts.ProductPublished {
				return nil
			}
			if err := s.indexPublished(ctx, event); err != nil {
				return err
			}
			s.cache.Invalidate()
			return nil
		})
	if err != nil {
		slog.Error("search consumer stopped", "error", err)
	}
}

// indexPublished upserts a published product with every field a product card
// shows, once per event ID.
func (s *service) indexPublished(ctx context.Context, event contracts.Event[contracts.ProductPublishedData]) error {
	tx, err := s.db.Begin(ctx)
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
	data := event.Data
	category := strings.TrimSpace(data.Category)
	if category == "" {
		category = "Zgjedhje e veçantë"
	}
	if data.ImageURLs == nil {
		data.ImageURLs = []string{}
	}
	searchText := strings.Join([]string{data.Name, data.BrandName, data.SKU, category, data.MerchantName, data.MerchantID}, " ")
	_, err = tx.Exec(ctx,
		`INSERT INTO search_products(product_id,sku,name,brand_name,category,price_minor,currency,merchant_id,merchant_name,merchant_type,search_text,image_urls,
		 compare_at_price_minor,estimated_delivery_min_business_days,estimated_delivery_max_business_days)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
		 ON CONFLICT(product_id) DO UPDATE SET sku=EXCLUDED.sku,name=EXCLUDED.name,
		 brand_name=EXCLUDED.brand_name,
		 category=EXCLUDED.category,price_minor=EXCLUDED.price_minor,currency=EXCLUDED.currency,merchant_id=EXCLUDED.merchant_id,
		 merchant_name=EXCLUDED.merchant_name,merchant_type=EXCLUDED.merchant_type,
		 search_text=EXCLUDED.search_text,image_urls=EXCLUDED.image_urls,
		 compare_at_price_minor=EXCLUDED.compare_at_price_minor,
		 estimated_delivery_min_business_days=EXCLUDED.estimated_delivery_min_business_days,
		 estimated_delivery_max_business_days=EXCLUDED.estimated_delivery_max_business_days,updated_at=now()`,
		data.ProductID, data.SKU, data.Name, data.BrandName, category, data.PriceMinor, data.Currency,
		data.MerchantID, data.MerchantName, data.MerchantType, searchText, data.ImageURLs,
		data.CompareAtPriceMinor, data.EstimatedDeliveryMinBusinessDays, data.EstimatedDeliveryMaxBusinessDays)
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return nil
}
