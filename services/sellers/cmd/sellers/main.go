package main

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/dbx"
	"github.com/shopclass/commerce/platform/eventbus"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/ids"
	"github.com/shopclass/commerce/platform/migrate"
	"github.com/shopclass/commerce/platform/principal"
)

//go:embed migrations/*.sql
var migrations embed.FS

type app struct {
	db             *pgxpool.Pool
	internalSecret string
}
type applicationRequest struct {
	LegalName       string `json:"legalName"`
	StoreName       string `json:"storeName"`
	ProfileImageURL string `json:"profileImageUrl"`
	TaxNumber       string `json:"taxNumber"`
	BusinessAddress string `json:"businessAddress"`
	ContactEmail    string `json:"contactEmail"`
}
type seller struct {
	ID              string `json:"id"`
	LegalName       string `json:"legalName"`
	StoreName       string `json:"storeName"`
	Status          string `json:"status"`
	ProfileImageURL string `json:"profileImageUrl,omitempty"`
	TaxNumber       string `json:"taxNumber,omitempty"`
	BusinessAddress string `json:"businessAddress,omitempty"`
	ContactEmail    string `json:"contactEmail,omitempty"`
}

// validBusinessDetails checks the seller-of-record fields (all required for
// new applications: they appear on the seller's invoices).
func validBusinessDetails(q applicationRequest) bool {
	tax, address, email := strings.TrimSpace(q.TaxNumber), strings.TrimSpace(q.BusinessAddress), strings.TrimSpace(q.ContactEmail)
	parsed, err := mail.ParseAddress(email)
	return tax != "" && len(tax) <= 40 && address != "" && len(address) <= 300 &&
		err == nil && parsed.Address == email && len(email) <= 254
}

type merchantProfile struct {
	ID              string `json:"id"`
	StoreName       string `json:"storeName"`
	ProfileImageURL string `json:"profileImageUrl,omitempty"`
}

func main() {
	httpx.RefuseDevelopmentSecrets()
	ctx, stop := httpx.NewSignalContext()
	defer stop()
	db, err := dbx.NewPool(ctx, required("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err = dbx.Ping(ctx, db); err != nil {
		log.Fatal(err)
	}
	if err := migrate.Apply(ctx, db, migrations, "migrations"); err != nil {
		log.Fatal(err)
	}
	a := &app{db: db, internalSecret: required("AUTH_GATEWAY_SECRET")}
	go relay(ctx, db, strings.Split(required("KAFKA_BOOTSTRAP_SERVERS"), ","))
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", a.health)
	m.HandleFunc("GET /livez", httpx.Liveness)
	m.HandleFunc("GET /readyz", a.health)
	m.HandleFunc("POST /v1/seller/applications", a.apply)
	m.HandleFunc("GET /v1/seller/dashboard", a.dashboard)
	m.HandleFunc("GET /v1/seller/directory", a.directory)
	m.HandleFunc("PUT /v1/seller/profile", a.updateProfile)
	m.HandleFunc("GET /v1/admin/sellers", a.list)
	m.HandleFunc("POST /v1/admin/sellers/{id}/approve", a.approve)
	m.HandleFunc("POST /v1/admin/sellers/{id}/suspend", a.suspend)
	m.HandleFunc("GET /internal/seller/resolve", a.resolve)
	if err := httpx.Serve(ctx, httpx.NewServer(":8093", httpx.Correlation(principal.Protect(httpx.WithPoolAndOutboxMetrics(m, os.Getenv("METRICS_TOKEN"), db))))); err != nil {
		log.Fatal(err)
	}
}
func required(key string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	log.Fatalf("%s is required", key)
	return ""
}
func (a *app) health(w http.ResponseWriter, r *http.Request) {
	if dbx.Ping(r.Context(), a.db) != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "ok"})
}
func callerID(r *http.Request) string { return strings.TrimSpace(r.Header.Get("X-Customer-ID")) }
func adminModerationAllowed(role string) bool {
	return role == "ADMIN" || role == "SUPER_ADMIN"
}
func validProfileImageURL(raw string) bool {
	if raw == "" {
		return true
	}
	if len(raw) > 2048 {
		return false
	}
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Scheme == "https" && parsed.Hostname() != "" && parsed.User == nil
}
func (a *app) apply(w http.ResponseWriter, r *http.Request) {
	owner := callerID(r)
	var q applicationRequest
	if owner == "" {
		httpx.Error(w, 401, "sign in to apply as a seller")
		return
	}
	if json.NewDecoder(r.Body).Decode(&q) != nil || strings.TrimSpace(q.LegalName) == "" ||
		strings.TrimSpace(q.StoreName) == "" || !validProfileImageURL(strings.TrimSpace(q.ProfileImageURL)) || !validBusinessDetails(q) {
		httpx.Error(w, 400, "legalName, storeName, taxNumber, businessAddress and a valid contactEmail are required; profileImageUrl must be a public HTTPS URL")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer rollbackSellerTransaction(tx)
	var existing seller
	err = tx.QueryRow(r.Context(), "SELECT s.id,s.legal_name,s.store_name,s.status,s.profile_image_url FROM sellers s JOIN seller_users su ON su.seller_id=s.id WHERE su.user_id=$1", owner).Scan(&existing.ID, &existing.LegalName, &existing.StoreName, &existing.Status, &existing.ProfileImageURL)
	if err == nil {
		httpx.JSON(w, 200, existing)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, 503, "could not check existing seller application")
		return
	}
	s := seller{
		ID: ids.New(), LegalName: strings.TrimSpace(q.LegalName), StoreName: strings.TrimSpace(q.StoreName),
		Status: "PENDING", ProfileImageURL: strings.TrimSpace(q.ProfileImageURL),
		TaxNumber: strings.TrimSpace(q.TaxNumber), BusinessAddress: strings.TrimSpace(q.BusinessAddress),
		ContactEmail: strings.TrimSpace(q.ContactEmail),
	}
	if _, err = tx.Exec(r.Context(), "INSERT INTO sellers(id,legal_name,store_name,status,profile_image_url,tax_number,business_address,contact_email) VALUES($1,$2,$3,$4,$5,$6,$7,$8)", s.ID, s.LegalName, s.StoreName, s.Status, s.ProfileImageURL, s.TaxNumber, s.BusinessAddress, s.ContactEmail); err != nil {
		httpx.Error(w, 500, "could not create seller application")
		return
	}
	if _, err = tx.Exec(r.Context(), "INSERT INTO seller_users(seller_id,user_id,seller_role) VALUES($1,$2,'OWNER')", s.ID, owner); err != nil {
		httpx.Error(w, 500, "could not link seller owner")
		return
	}
	if err = queue(r.Context(), tx, contracts.SellerSubmitted, s, owner, r.Header.Get("X-Correlation-ID")); err != nil {
		httpx.Error(w, 500, "could not queue seller event")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not save seller application")
		return
	}
	httpx.JSON(w, 201, s)
}
func (a *app) dashboard(w http.ResponseWriter, r *http.Request) {
	s, err := a.sellerForUser(r.Context(), callerID(r))
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, 404, "seller account not found")
		return
	}
	if err != nil {
		httpx.Error(w, 503, "could not load seller account")
		return
	}
	httpx.JSON(w, 200, s)
}
func (a *app) directory(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), "SELECT id,store_name,profile_image_url FROM sellers WHERE status='APPROVED' ORDER BY lower(store_name),id")
	if err != nil {
		httpx.Error(w, 503, "could not load seller directory")
		return
	}
	defer rows.Close()
	merchants := make([]merchantProfile, 0)
	for rows.Next() {
		var merchant merchantProfile
		if err := rows.Scan(&merchant.ID, &merchant.StoreName, &merchant.ProfileImageURL); err != nil {
			httpx.Error(w, 503, "could not read seller directory")
			return
		}
		merchants = append(merchants, merchant)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, 503, "could not read seller directory")
		return
	}
	httpx.JSON(w, 200, merchants)
}
func (a *app) updateProfile(w http.ResponseWriter, r *http.Request) {
	var request struct {
		ProfileImageURL string `json:"profileImageUrl"`
	}
	if json.NewDecoder(r.Body).Decode(&request) != nil {
		httpx.Error(w, 400, "profileImageUrl must be a public HTTPS URL")
		return
	}
	request.ProfileImageURL = strings.TrimSpace(request.ProfileImageURL)
	if !validProfileImageURL(request.ProfileImageURL) {
		httpx.Error(w, 400, "profileImageUrl must be a public HTTPS URL")
		return
	}
	current, err := a.sellerForUser(r.Context(), callerID(r))
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, 404, "seller account not found")
		return
	}
	if err != nil {
		httpx.Error(w, 503, "could not load seller account")
		return
	}
	if _, err = a.db.Exec(r.Context(), "UPDATE sellers SET profile_image_url=$2 WHERE id=$1", current.ID, request.ProfileImageURL); err != nil {
		httpx.Error(w, 503, "could not save seller profile")
		return
	}
	current.ProfileImageURL = request.ProfileImageURL
	httpx.JSON(w, 200, current)
}
func (a *app) list(w http.ResponseWriter, r *http.Request) {
	if !adminModerationAllowed(r.Header.Get("X-Principal-Role")) {
		httpx.Error(w, 403, "administrator role required")
		return
	}
	rows, err := a.db.Query(r.Context(), "SELECT id,legal_name,store_name,status FROM sellers ORDER BY created_at DESC")
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer rows.Close()
	sellers := []seller{}
	for rows.Next() {
		var s seller
		if err := rows.Scan(&s.ID, &s.LegalName, &s.StoreName, &s.Status); err != nil {
			httpx.Error(w, 500, "could not decode seller")
			return
		}
		sellers = append(sellers, s)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, 503, "could not read seller applications")
		return
	}
	httpx.JSON(w, 200, sellers)
}
func (a *app) approve(w http.ResponseWriter, r *http.Request) {
	if !adminModerationAllowed(r.Header.Get("X-Principal-Role")) {
		httpx.Error(w, 403, "administrator role required")
		return
	}
	id := r.PathValue("id")
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer rollbackSellerTransaction(tx)
	var s seller
	err = tx.QueryRow(r.Context(), "UPDATE sellers SET status='APPROVED',approved_at=now(),approved_by=$2 WHERE id=$1 AND status='PENDING' RETURNING id,legal_name,store_name,status,tax_number,business_address,contact_email", id, callerID(r)).Scan(&s.ID, &s.LegalName, &s.StoreName, &s.Status, &s.TaxNumber, &s.BusinessAddress, &s.ContactEmail)
	if err != nil {
		httpx.Error(w, 404, "pending seller not found")
		return
	}
	if err = queue(r.Context(), tx, contracts.SellerApproved, s, id, r.Header.Get("X-Correlation-ID")); err != nil {
		httpx.Error(w, 500, "could not queue seller event")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not approve seller")
		return
	}
	httpx.JSON(w, 200, s)
}
func (a *app) suspend(w http.ResponseWriter, r *http.Request) {
	if !adminModerationAllowed(r.Header.Get("X-Principal-Role")) {
		httpx.Error(w, 403, "administrator role required")
		return
	}
	id := r.PathValue("id")
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer rollbackSellerTransaction(tx)
	var s seller
	err = tx.QueryRow(r.Context(), "UPDATE sellers SET status='SUSPENDED' WHERE id=$1 AND status='APPROVED' RETURNING id,legal_name,store_name,status", id).Scan(&s.ID, &s.LegalName, &s.StoreName, &s.Status)
	if err != nil {
		httpx.Error(w, 404, "approved seller not found")
		return
	}
	if err = queue(r.Context(), tx, contracts.SellerSuspended, s, id, r.Header.Get("X-Correlation-ID")); err != nil {
		httpx.Error(w, 500, "could not queue seller event")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not suspend seller")
		return
	}
	httpx.JSON(w, 200, s)
}
func (a *app) resolve(w http.ResponseWriter, r *http.Request) {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Gateway-Auth")), []byte(a.internalSecret)) != 1 {
		httpx.Error(w, 403, "gateway authorization required")
		return
	}
	if sellerID := strings.TrimSpace(r.Header.Get("X-Seller-ID")); sellerID != "" {
		var s seller
		err := a.db.QueryRow(r.Context(), "SELECT id,legal_name,store_name,status FROM sellers WHERE id=$1 AND status='APPROVED'", sellerID).
			Scan(&s.ID, &s.LegalName, &s.StoreName, &s.Status)
		if err != nil {
			httpx.Error(w, 403, "approved seller account required")
			return
		}
		httpx.JSON(w, 200, map[string]string{"sellerId": s.ID, "sellerName": s.StoreName})
		return
	}
	s, err := a.sellerForUser(r.Context(), r.Header.Get("X-User-ID"))
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && s.Status != "APPROVED") {
		httpx.Error(w, 403, "approved seller account required")
		return
	}
	if err != nil {
		httpx.Error(w, 503, "could not resolve seller account")
		return
	}
	httpx.JSON(w, 200, map[string]string{"sellerId": s.ID, "sellerName": s.StoreName})
}
func (a *app) sellerForUser(ctx context.Context, userID string) (seller, error) {
	var s seller
	if userID == "" {
		return s, pgx.ErrNoRows
	}
	err := a.db.QueryRow(ctx, "SELECT s.id,s.legal_name,s.store_name,s.status,s.profile_image_url FROM sellers s JOIN seller_users su ON su.seller_id=s.id WHERE su.user_id=$1", userID).Scan(&s.ID, &s.LegalName, &s.StoreName, &s.Status, &s.ProfileImageURL)
	return s, err
}
func rollbackSellerTransaction(tx pgx.Tx) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		slog.Warn("could not roll back seller transaction", "error", err)
	}
}

func queue(ctx context.Context, tx pgx.Tx, typ string, s seller, key, correlation string) error {
	e := contracts.Event[contracts.SellerData]{ID: ids.New(), Type: typ, Version: 1, OccurredAt: time.Now().UTC(), CorrelationID: correlation, Traceparent: contracts.Traceparent(ctx), Key: key, Data: contracts.SellerData{SellerID: s.ID, Name: s.StoreName, LegalName: s.LegalName,
		TaxNumber: s.TaxNumber, BusinessAddress: s.BusinessAddress, ContactEmail: s.ContactEmail}}
	payload, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)", e.ID, "marketplace.sellers.v1", e.Key, payload, e.OccurredAt)
	return err
}
func relay(ctx context.Context, db *pgxpool.Pool, brokers []string) {
	eventbus.RunOutboxRelay(ctx, db, brokers)
}
