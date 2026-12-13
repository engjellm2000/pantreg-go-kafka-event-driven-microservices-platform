package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"runtime"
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
	"github.com/shopclass/commerce/platform/staff"
	"golang.org/x/crypto/argon2"
)

//go:embed migrations/*.sql
var migrations embed.FS

const sessionCookie = "shopclass_session"

type app struct {
	db                    *pgxpool.Pool
	pepper, gatewaySecret string
	publicURL             string
	oauthProviders        map[string]oauthProviderConfig
	secureCookie          bool
	exposeDevTokens       bool
}
type registerRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"displayName"`
	FirstName   string `json:"firstName"`
	LastName    string `json:"lastName"`
	// OffersOptIn: the sign-up form's "email me offers" box (unticked by default).
	OffersOptIn bool `json:"offersOptIn"`
}
type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	TOTPCode string `json:"totpCode"`
}
type passwordChangeRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
	ConfirmPassword string `json:"confirmPassword"`
}
type tokenRequest struct {
	Token string `json:"token"`
}
type userResponse struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
}
type profileRequest struct {
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	BirthDate string `json:"birthDate"`
	Gender    string `json:"gender"`
	Phone     string `json:"phone"`
}
type profileResponse struct {
	Email       string `json:"email"`
	FirstName   string `json:"firstName"`
	LastName    string `json:"lastName"`
	BirthDate   string `json:"birthDate"`
	Gender      string `json:"gender"`
	Phone       string `json:"phone"`
	DisplayName string `json:"displayName"`
}
type addressRequest struct {
	Label      string `json:"label"`
	Recipient  string `json:"recipient"`
	Phone      string `json:"phone"`
	Street     string `json:"street"`
	City       string `json:"city"`
	PostalCode string `json:"postalCode"`
	Note       string `json:"note"`
	IsDefault  bool   `json:"isDefault"`
}
type addressResponse struct {
	ID         string    `json:"id"`
	Label      string    `json:"label"`
	Recipient  string    `json:"recipient"`
	Phone      string    `json:"phone"`
	Street     string    `json:"street"`
	City       string    `json:"city"`
	PostalCode string    `json:"postalCode"`
	Note       string    `json:"note"`
	IsDefault  bool      `json:"isDefault"`
	CreatedAt  time.Time `json:"createdAt"`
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
	secureCookie := os.Getenv("COOKIE_SECURE") != "false"
	exposeDevTokens := os.Getenv("IDENTITY_DEV_EXPOSE_TOKENS") == "true"
	publicURL := required("APP_PUBLIC_URL")
	if err := validateIdentityConfig(publicURL, secureCookie, exposeDevTokens); err != nil {
		log.Fatal(err)
	}
	oauthProviders, err := loadOAuthProviders(ctx, publicURL)
	if err != nil {
		log.Fatal(err)
	}
	a := &app{
		db: db, pepper: required("IDENTITY_PASSWORD_PEPPER"), gatewaySecret: required("AUTH_GATEWAY_SECRET"),
		publicURL: strings.TrimRight(publicURL, "/"), oauthProviders: oauthProviders,
		secureCookie: secureCookie, exposeDevTokens: exposeDevTokens,
	}
	go relay(ctx, db, strings.Split(required("KAFKA_BOOTSTRAP_SERVERS"), ","))
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", a.health)
	m.HandleFunc("GET /livez", httpx.Liveness)
	m.HandleFunc("GET /readyz", a.health)
	m.HandleFunc("POST /v1/auth/register", a.register)
	m.HandleFunc("POST /v1/auth/verify-email", a.verify)
	m.HandleFunc("POST /v1/auth/login", a.login)
	m.HandleFunc("POST /v1/auth/lookup", a.lookup)
	m.HandleFunc("GET /v1/auth/oauth/providers", a.oauthProvidersList)
	m.HandleFunc("GET /v1/auth/oauth/{provider}/start", a.oauthStart)
	m.HandleFunc("GET /v1/auth/oauth/{provider}/callback", a.oauthCallback)
	m.HandleFunc("POST /v1/auth/logout", a.logout)
	m.HandleFunc("POST /v1/auth/password", a.changePassword)
	m.HandleFunc("GET /v1/auth/me", a.me)
	m.HandleFunc("GET /v1/auth/profile", a.getProfile)
	m.HandleFunc("PUT /v1/auth/profile", a.updateProfile)
	m.HandleFunc("GET /v1/auth/preferences", a.getPreferences)
	m.HandleFunc("PUT /v1/auth/preferences", a.updatePreferences)
	m.HandleFunc("GET /v1/auth/addresses", a.listAddresses)
	m.HandleFunc("POST /v1/auth/addresses", a.createAddress)
	m.HandleFunc("PUT /v1/auth/addresses/{id}", a.updateAddress)
	m.HandleFunc("DELETE /v1/auth/addresses/{id}", a.deleteAddress)
	m.HandleFunc("GET /v1/auth/introspect", a.introspect)
	m.HandleFunc("POST /v1/auth/password/forgot", a.forgotPassword)
	m.HandleFunc("POST /v1/auth/password/reset", a.resetPassword)
	m.HandleFunc("POST /v1/auth/verify-email/resend", a.resendVerification)
	m.HandleFunc("GET /v1/auth/export", a.exportAccount)
	m.HandleFunc("POST /v1/auth/account/delete", a.deleteAccount)
	m.HandleFunc("POST /v1/auth/mfa/setup", a.mfaSetup)
	m.HandleFunc("POST /v1/auth/mfa/enable", a.mfaEnable)
	m.HandleFunc("POST /v1/auth/mfa/disable", a.mfaDisable)
	m.HandleFunc("GET /v1/admin/users", a.adminFindUser)
	m.HandleFunc("POST /v1/admin/users/{id}/roles", a.adminGrantRole)
	m.HandleFunc("DELETE /v1/admin/users/{id}/roles/{role}", a.adminRevokeRole)
	go a.pruneCredentials(ctx)
	if err := httpx.Serve(ctx, httpx.NewServer(":8090", httpx.Correlation(principal.Protect(httpx.WithPoolAndOutboxMetrics(m, os.Getenv("METRICS_TOKEN"), db))))); err != nil {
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

func validateIdentityConfig(publicURL string, secureCookie, exposeDevTokens bool) error {
	parsed, err := url.Parse(publicURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		(parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.User != nil {
		return errors.New("APP_PUBLIC_URL must be an HTTP or HTTPS origin without a path, query, or fragment")
	}
	if parsed.Scheme == "https" && !secureCookie {
		return errors.New("COOKIE_SECURE must be true when APP_PUBLIC_URL uses HTTPS")
	}
	if parsed.Scheme == "https" && exposeDevTokens {
		return errors.New("IDENTITY_DEV_EXPOSE_TOKENS must be false when APP_PUBLIC_URL uses HTTPS")
	}
	return nil
}

func (a *app) health(w http.ResponseWriter, r *http.Request) {
	if dbx.Ping(r.Context(), a.db) != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "ok"})
}
func normalizedEmail(raw string) (string, error) {
	addr, err := mail.ParseAddress(strings.TrimSpace(raw))
	if err != nil || addr.Address != strings.TrimSpace(raw) {
		return "", errors.New("invalid email")
	}
	return strings.ToLower(addr.Address), nil
}
func randomToken() (string, []byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(token))
	return token, sum[:], nil
}
func (a *app) register(w http.ResponseWriter, r *http.Request) {
	var q registerRequest
	if json.NewDecoder(r.Body).Decode(&q) != nil || len(q.Password) < 12 || len(q.Password) > 128 {
		httpx.Error(w, 400, "email, name and a password of at least 12 characters are required")
		return
	}
	firstName, lastName := strings.TrimSpace(q.FirstName), strings.TrimSpace(q.LastName)
	if firstName == "" && lastName == "" {
		name := strings.Fields(strings.TrimSpace(q.DisplayName))
		if len(name) > 0 {
			firstName = name[0]
			lastName = strings.Join(name[1:], " ")
		}
	}
	if !validName(firstName) || !validName(lastName) {
		httpx.Error(w, 400, "first and last name are required")
		return
	}
	displayName := firstName + " " + lastName
	email, err := normalizedEmail(q.Email)
	if err != nil {
		httpx.Error(w, 400, "valid email is required")
		return
	}
	hash, err := hashPassword(q.Password, a.pepper)
	if err != nil {
		httpx.Error(w, 500, "could not protect password")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	id := ids.New()
	tag, err := tx.Exec(r.Context(), `INSERT INTO users(id,email,display_name,password_hash,offers_opt_in,offers_updated_at)
		VALUES($1,$2,$3,$4,$5,CASE WHEN $5 THEN now() END) ON CONFLICT(email) DO NOTHING`, id, email, displayName, hash, q.OffersOptIn)
	if err != nil {
		httpx.Error(w, 500, "could not create account")
		return
	}
	if tag.RowsAffected() != 1 {
		httpx.Error(w, 409, "email already registered")
		return
	}
	if _, err = tx.Exec(r.Context(), "INSERT INTO user_profiles(user_id,first_name,last_name) VALUES($1,$2,$3)", id, firstName, lastName); err != nil {
		httpx.Error(w, 500, "could not save account details")
		return
	}
	if _, err = tx.Exec(r.Context(), "INSERT INTO user_roles(user_id,role_name) SELECT id,'CUSTOMER' FROM users WHERE email=$1 ON CONFLICT DO NOTHING", email); err != nil {
		httpx.Error(w, 500, "could not assign account role")
		return
	}
	token, tokenHash, err := randomToken()
	if err != nil {
		httpx.Error(w, 500, "could not create verification")
		return
	}
	_, err = tx.Exec(r.Context(), "INSERT INTO verification_tokens(token_hash,user_id,expires_at) SELECT $1,id,now()+interval '24 hours' FROM users WHERE email=$2", tokenHash, email)
	if err != nil {
		httpx.Error(w, 500, "could not prepare verification")
		return
	}
	publicURL := strings.TrimRight(required("APP_PUBLIC_URL"), "/")
	emailEvent := contracts.Event[contracts.EmailRequestedData]{ID: ids.New(), Type: contracts.EmailRequested, Version: 1, OccurredAt: time.Now().UTC(), CorrelationID: r.Header.Get("X-Correlation-ID"), Traceparent: contracts.Traceparent(r.Context()), Key: id, Data: contracts.EmailRequestedData{Recipient: email, Subject: "Verifiko emailin tënd në Pantreg", Body: "Mirë se erdhe në Pantreg. Verifiko emailin: " + publicURL + "/verify?token=" + token}}
	payload, _ := json.Marshal(emailEvent)
	if _, err = tx.Exec(r.Context(), "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)", emailEvent.ID, "commerce.notifications.v1", id, payload, emailEvent.OccurredAt); err != nil {
		httpx.Error(w, 500, "could not queue verification email")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not create account")
		return
	}
	response := map[string]any{"status": "verification_required"}
	if a.exposeDevTokens {
		response["verificationToken"] = token
	}
	httpx.JSON(w, 202, response)
}
func (a *app) verify(w http.ResponseWriter, r *http.Request) {
	var q tokenRequest
	if json.NewDecoder(r.Body).Decode(&q) != nil || q.Token == "" {
		httpx.Error(w, 400, "verification token is required")
		return
	}
	sum := sha256.Sum256([]byte(q.Token))
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "database unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	var userID string
	err = tx.QueryRow(r.Context(), "UPDATE verification_tokens SET used_at=now() WHERE token_hash=$1 AND used_at IS NULL AND expires_at>now() RETURNING user_id", sum[:]).Scan(&userID)
	if err != nil {
		httpx.Error(w, 400, "verification link is invalid or expired")
		return
	}
	// Only the first verification counts: it is what earns the first-order coupon.
	var email string
	var offersOptIn bool
	err = tx.QueryRow(r.Context(), "UPDATE users SET verified_at=now() WHERE id=$1 AND verified_at IS NULL RETURNING email,offers_opt_in", userID).Scan(&email, &offersOptIn)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	} else if err == nil {
		err = queueCustomerVerified(r.Context(), tx, userID, email, offersOptIn)
	}
	if err != nil {
		httpx.Error(w, 500, "could not verify account")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 500, "could not verify account")
		return
	}
	httpx.JSON(w, 200, map[string]string{"status": "verified"})
}
func (a *app) login(w http.ResponseWriter, r *http.Request) {
	var q loginRequest
	if json.NewDecoder(r.Body).Decode(&q) != nil {
		httpx.Error(w, 400, "email and password are required")
		return
	}
	email, err := normalizedEmail(q.Email)
	if err != nil {
		httpx.Error(w, 401, "Emaili ose fjalëkalimi nuk janë të saktë.")
		return
	}
	var u userResponse
	var hash string
	var verified *time.Time
	err = a.db.QueryRow(r.Context(), "SELECT id,email,display_name,password_hash,verified_at FROM users WHERE email=$1 AND deleted_at IS NULL", email).Scan(&u.ID, &u.Email, &u.DisplayName, &hash, &verified)
	if err != nil {
		// Spend the same hashing work for unknown emails so response time
		// does not reveal which addresses have accounts.
		verifyPassword(q.Password, a.pepper, dummyPasswordHash)
	}
	if err != nil || !verifyPassword(q.Password, a.pepper, hash) {
		httpx.Error(w, 401, "Emaili ose fjalëkalimi nuk janë të saktë.")
		return
	}
	if verified == nil {
		httpx.Error(w, 403, "Verifiko adresën e emailit para se të hyni.")
		return
	}
	if a.mfaEnabled(r.Context(), u.ID) {
		if strings.TrimSpace(q.TOTPCode) == "" {
			httpx.JSON(w, http.StatusUnauthorized, map[string]any{"error": "Shkruaj kodin nga aplikacioni i autentikimit.", "mfaRequired": true})
			return
		}
		if ok, mfaErr := a.checkMFA(r.Context(), u.ID, q.TOTPCode); mfaErr != nil || !ok {
			httpx.JSON(w, http.StatusUnauthorized, map[string]any{"error": "Kodi i autentikimit nuk është i saktë.", "mfaRequired": true})
			return
		}
	}
	token, tokenHash, err := randomToken()
	if err != nil {
		httpx.Error(w, 500, "could not create session")
		return
	}
	_, err = a.db.Exec(r.Context(), "INSERT INTO sessions(id,user_id,token_hash,expires_at) VALUES($1,$2,$3,now()+interval '7 days')", ids.New(), u.ID, tokenHash)
	if err != nil {
		httpx.Error(w, 500, "could not create session")
		return
	}
	a.writeCookie(w, token, time.Now().Add(7*24*time.Hour))
	httpx.JSON(w, 200, u)
}
func (a *app) current(r *http.Request) (userResponse, []byte, error) {
	var u userResponse
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return u, nil, err
	}
	sum := sha256.Sum256([]byte(c.Value))
	err = a.db.QueryRow(r.Context(), "SELECT u.id,u.email,u.display_name FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at>now() AND u.verified_at IS NOT NULL AND u.deleted_at IS NULL", sum[:]).Scan(&u.ID, &u.Email, &u.DisplayName)
	return u, sum[:], err
}
func (a *app) me(w http.ResponseWriter, r *http.Request) {
	u, _, err := a.current(r)
	if err != nil {
		status, message := sessionLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	role, _ := a.highestRole(r.Context(), u.ID)
	mfa := a.mfaEnabled(r.Context(), u.ID)
	httpx.JSON(w, 200, map[string]any{"id": u.ID, "email": u.Email, "displayName": u.DisplayName, "role": role,
		"mfaEnabled": mfa, "mfaRequired": staff.IsStaff(role) && requireAdminMFA() && !mfa})
}

func (a *app) highestRole(ctx context.Context, userID string) (string, error) {
	role := "CUSTOMER"
	err := a.db.QueryRow(ctx, "SELECT role_name FROM user_roles WHERE user_id=$1 ORDER BY CASE role_name WHEN 'SUPER_ADMIN' THEN 1 WHEN 'ADMIN' THEN 2 WHEN 'FINANCE_AGENT' THEN 3 WHEN 'SUPPORT_AGENT' THEN 4 WHEN 'WAREHOUSE_AGENT' THEN 5 ELSE 6 END LIMIT 1", userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "CUSTOMER", nil
	}
	return role, err
}

// dummyPasswordHash equalises login timing for unknown accounts.
var dummyPasswordHash = func() string {
	hash, err := hashPassword("timing-equaliser-not-a-password", "")
	if err != nil {
		return ""
	}
	return hash
}()

// pruneCredentials deletes expired sessions, tokens and OAuth states daily.
func (a *app) pruneCredentials(ctx context.Context) {
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		for _, statement := range []string{
			`DELETE FROM sessions WHERE expires_at < now()-interval '30 days'`,
			`DELETE FROM verification_tokens WHERE expires_at < now()-interval '7 days'`,
			`DELETE FROM password_reset_tokens WHERE expires_at < now()-interval '7 days'`,
			`DELETE FROM oauth_states WHERE expires_at < now()-interval '1 day'`,
		} {
			if _, err := a.db.Exec(ctx, statement); err != nil && ctx.Err() == nil {
				log.Printf("credential pruning failed: %v", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *app) getProfile(w http.ResponseWriter, r *http.Request) {
	u, _, err := a.current(r)
	if err != nil {
		status, message := sessionLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	var profile profileResponse
	err = a.db.QueryRow(r.Context(), `
		SELECT u.email, p.first_name, p.last_name,
			COALESCE(to_char(p.birth_date, 'YYYY-MM-DD'), ''), p.gender, p.phone, u.display_name
		FROM users u JOIN user_profiles p ON p.user_id=u.id WHERE u.id=$1`, u.ID).
		Scan(&profile.Email, &profile.FirstName, &profile.LastName, &profile.BirthDate, &profile.Gender, &profile.Phone, &profile.DisplayName)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not load account details")
		return
	}
	httpx.JSON(w, http.StatusOK, profile)
}

func (a *app) updateProfile(w http.ResponseWriter, r *http.Request) {
	u, _, err := a.current(r)
	if err != nil {
		status, message := sessionLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	var q profileRequest
	if decodeJSON(w, r, &q) != nil || !validName(q.FirstName) || !validName(q.LastName) ||
		len(q.Phone) > 50 || (q.Gender != "" && q.Gender != "MALE" && q.Gender != "FEMALE") {
		httpx.Error(w, http.StatusBadRequest, "valid first name, last name, birth date, gender and phone are required")
		return
	}
	q.FirstName, q.LastName, q.Phone = strings.TrimSpace(q.FirstName), strings.TrimSpace(q.LastName), strings.TrimSpace(q.Phone)
	if q.BirthDate != "" {
		birthDate, parseErr := time.Parse("2006-01-02", q.BirthDate)
		if parseErr != nil || birthDate.Format("2006-01-02") != q.BirthDate || birthDate.After(time.Now()) {
			httpx.Error(w, http.StatusBadRequest, "birth date must be a valid date in the past")
			return
		}
	}
	displayName := q.FirstName + " " + q.LastName
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "identity service unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	_, err = tx.Exec(r.Context(), `
		UPDATE user_profiles SET first_name=$2, last_name=$3, birth_date=NULLIF($4,'')::date,
			gender=$5, phone=$6, updated_at=now() WHERE user_id=$1`,
		u.ID, q.FirstName, q.LastName, q.BirthDate, q.Gender, q.Phone)
	if err == nil {
		_, err = tx.Exec(r.Context(), "UPDATE users SET display_name=$2 WHERE id=$1", u.ID, displayName)
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not save account details")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not save account details")
		return
	}
	httpx.JSON(w, http.StatusOK, profileResponse{
		Email: u.Email, FirstName: q.FirstName, LastName: q.LastName,
		BirthDate: q.BirthDate, Gender: q.Gender, Phone: q.Phone, DisplayName: displayName,
	})
}

func (a *app) listAddresses(w http.ResponseWriter, r *http.Request) {
	u, _, err := a.current(r)
	if err != nil {
		status, message := sessionLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	rows, err := a.db.Query(r.Context(), `
		SELECT id,label,recipient,phone,street,city,postal_code,note,is_default,created_at
		FROM customer_addresses WHERE user_id=$1 ORDER BY is_default DESC, created_at DESC`, u.ID)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not load saved addresses")
		return
	}
	defer rows.Close()
	addresses := make([]addressResponse, 0)
	for rows.Next() {
		var address addressResponse
		if err := rows.Scan(&address.ID, &address.Label, &address.Recipient, &address.Phone, &address.Street,
			&address.City, &address.PostalCode, &address.Note, &address.IsDefault, &address.CreatedAt); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "could not load saved addresses")
			return
		}
		addresses = append(addresses, address)
	}
	if err := rows.Err(); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not load saved addresses")
		return
	}
	httpx.JSON(w, http.StatusOK, addresses)
}

func (a *app) createAddress(w http.ResponseWriter, r *http.Request) {
	u, _, err := a.current(r)
	if err != nil {
		status, message := sessionLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	var q addressRequest
	if decodeJSON(w, r, &q) != nil || !validAddress(q) {
		httpx.Error(w, http.StatusBadRequest, "valid address details are required")
		return
	}
	normalizeAddress(&q)
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "identity service unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	var count int
	if err = tx.QueryRow(r.Context(), "SELECT count(*) FROM customer_addresses WHERE user_id=$1", u.ID).Scan(&count); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not save address")
		return
	}
	if count >= 20 {
		httpx.Error(w, http.StatusConflict, "you can save up to 20 addresses")
		return
	}
	q.IsDefault = q.IsDefault || count == 0
	if q.IsDefault {
		if _, err = tx.Exec(r.Context(), "UPDATE customer_addresses SET is_default=false, updated_at=now() WHERE user_id=$1", u.ID); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "could not save address")
			return
		}
	}
	address := addressResponse{ID: ids.New(), Label: q.Label, Recipient: q.Recipient, Phone: q.Phone,
		Street: q.Street, City: q.City, PostalCode: q.PostalCode, Note: q.Note, IsDefault: q.IsDefault}
	err = tx.QueryRow(r.Context(), `
		INSERT INTO customer_addresses(id,user_id,label,recipient,phone,street,city,postal_code,note,is_default)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING created_at`,
		address.ID, u.ID, address.Label, address.Recipient, address.Phone, address.Street, address.City,
		address.PostalCode, address.Note, address.IsDefault).Scan(&address.CreatedAt)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not save address")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not save address")
		return
	}
	httpx.JSON(w, http.StatusCreated, address)
}

func (a *app) updateAddress(w http.ResponseWriter, r *http.Request) {
	u, _, err := a.current(r)
	if err != nil {
		status, message := sessionLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	var q addressRequest
	if decodeJSON(w, r, &q) != nil || !validAddress(q) {
		httpx.Error(w, http.StatusBadRequest, "valid address details are required")
		return
	}
	normalizeAddress(&q)
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "identity service unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	if q.IsDefault {
		if _, err = tx.Exec(r.Context(), "UPDATE customer_addresses SET is_default=false, updated_at=now() WHERE user_id=$1", u.ID); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "could not save address")
			return
		}
	}
	var address addressResponse
	err = tx.QueryRow(r.Context(), `
		UPDATE customer_addresses SET label=$3,recipient=$4,phone=$5,street=$6,city=$7,postal_code=$8,
			note=$9,is_default=$10,updated_at=now()
		WHERE id=$1 AND user_id=$2
		RETURNING id,label,recipient,phone,street,city,postal_code,note,is_default,created_at`,
		r.PathValue("id"), u.ID, q.Label, q.Recipient, q.Phone, q.Street, q.City, q.PostalCode,
		q.Note, q.IsDefault).Scan(&address.ID, &address.Label, &address.Recipient, &address.Phone,
		&address.Street, &address.City, &address.PostalCode, &address.Note, &address.IsDefault, &address.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "saved address not found")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not save address")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not save address")
		return
	}
	httpx.JSON(w, http.StatusOK, address)
}

func (a *app) deleteAddress(w http.ResponseWriter, r *http.Request) {
	u, _, err := a.current(r)
	if err != nil {
		status, message := sessionLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "identity service unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	var wasDefault bool
	err = tx.QueryRow(r.Context(), "DELETE FROM customer_addresses WHERE id=$1 AND user_id=$2 RETURNING is_default", r.PathValue("id"), u.ID).Scan(&wasDefault)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.Error(w, http.StatusNotFound, "saved address not found")
		return
	}
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not delete address")
		return
	}
	if wasDefault {
		_, err = tx.Exec(r.Context(), `
			UPDATE customer_addresses SET is_default=true, updated_at=now()
			WHERE id=(SELECT id FROM customer_addresses WHERE user_id=$1 ORDER BY created_at DESC LIMIT 1)`, u.ID)
		if err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "could not update default address")
			return
		}
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not delete address")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("request must contain one JSON value")
	}
	return nil
}

func validName(value string) bool {
	value = strings.TrimSpace(value)
	return value != "" && len(value) <= 100 && !strings.ContainsAny(value, "\r\n")
}

func validAddress(address addressRequest) bool {
	return len(address.Label) <= 60 && validName(address.Label) &&
		len(address.Recipient) <= 160 && validName(address.Recipient) &&
		len(address.Phone) <= 50 && validName(address.Phone) &&
		len(address.Street) <= 300 && validName(address.Street) &&
		len(address.City) <= 120 && validName(address.City) &&
		len(address.PostalCode) <= 32 && len(address.Note) <= 1000
}

func normalizeAddress(address *addressRequest) {
	address.Label = strings.TrimSpace(address.Label)
	address.Recipient = strings.TrimSpace(address.Recipient)
	address.Phone = strings.TrimSpace(address.Phone)
	address.Street = strings.TrimSpace(address.Street)
	address.City = strings.TrimSpace(address.City)
	address.PostalCode = strings.TrimSpace(address.PostalCode)
	address.Note = strings.TrimSpace(address.Note)
}

func sessionLookupError(err error) (int, string) {
	if errors.Is(err, http.ErrNoCookie) || errors.Is(err, pgx.ErrNoRows) {
		return http.StatusUnauthorized, "not signed in"
	}
	return http.StatusServiceUnavailable, "identity service unavailable"
}

func (a *app) logout(w http.ResponseWriter, r *http.Request) {
	_, hash, err := a.current(r)
	if err == nil {
		_, _ = a.db.Exec(r.Context(), "UPDATE sessions SET revoked_at=now() WHERE token_hash=$1", hash)
	}
	a.writeCookie(w, "", time.Unix(0, 0))
	w.WriteHeader(http.StatusNoContent)
}

func (a *app) changePassword(w http.ResponseWriter, r *http.Request) {
	u, sessionHash, err := a.current(r)
	if err != nil {
		status, message := sessionLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	var q passwordChangeRequest
	if decodeJSON(w, r, &q) != nil || !validPasswordChange(q) {
		httpx.Error(w, http.StatusBadRequest, "current password and matching new passwords of 12 to 128 characters are required")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "identity service unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	var currentHash string
	if err = tx.QueryRow(r.Context(), "SELECT password_hash FROM users WHERE id=$1 FOR UPDATE", u.ID).Scan(&currentHash); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "identity service unavailable")
		return
	}
	if !verifyPassword(q.CurrentPassword, a.pepper, currentHash) {
		httpx.Error(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}
	if verifyPassword(q.NewPassword, a.pepper, currentHash) {
		httpx.Error(w, http.StatusBadRequest, "new password must be different from the current password")
		return
	}
	newHash, err := hashPassword(q.NewPassword, a.pepper)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not protect new password")
		return
	}
	if _, err = tx.Exec(r.Context(), "UPDATE users SET password_hash=$2 WHERE id=$1", u.ID, newHash); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not update password")
		return
	}
	if _, err = tx.Exec(r.Context(), `
		UPDATE sessions SET revoked_at=now()
		WHERE user_id=$1 AND token_hash<>$2 AND revoked_at IS NULL`, u.ID, sessionHash); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not secure other sessions")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not update password")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "password_updated"})
}

func validPasswordChange(q passwordChangeRequest) bool {
	return len(q.CurrentPassword) > 0 && len(q.CurrentPassword) <= 128 &&
		len(q.NewPassword) >= 12 && len(q.NewPassword) <= 128 &&
		q.NewPassword != q.CurrentPassword && q.NewPassword == q.ConfirmPassword
}

func (a *app) introspect(w http.ResponseWriter, r *http.Request) {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Gateway-Auth")), []byte(a.gatewaySecret)) != 1 {
		httpx.Error(w, 403, "gateway authorization required")
		return
	}
	u, _, err := a.current(r)
	if err != nil {
		status, message := sessionLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	role, err := a.highestRole(r.Context(), u.ID)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "identity service unavailable")
		return
	}
	if staff.IsStaff(role) && requireAdminMFA() && !a.mfaEnabled(r.Context(), u.ID) {
		// Staff power requires MFA; until enrolled the user acts as a
		// customer and can still reach the enrolment endpoints.
		role = "CUSTOMER"
	}
	httpx.JSON(w, 200, map[string]string{"customerId": u.ID, "principalRole": role, "email": u.Email})
}
func (a *app) writeCookie(w http.ResponseWriter, value string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: value, Path: "/", HttpOnly: true, Secure: a.secureCookie, SameSite: http.SameSiteLaxMode, Expires: expires, MaxAge: func() int {
		if value == "" {
			return -1
		}
		return int(time.Until(expires).Seconds())
	}()})
}

// argonSlots bounds concurrent Argon2 work: each hash holds 19 MiB and a full
// core for its duration, so a login burst queues instead of exhausting memory
// and starving every other request of CPU.
var argonSlots = make(chan struct{}, max(2, runtime.NumCPU()))

func argonIDKey(password, salt []byte, keyLen uint32) []byte {
	argonSlots <- struct{}{}
	defer func() { <-argonSlots }()
	return argon2.IDKey(password, salt, 2, 19*1024, 1, keyLen)
}

func hashPassword(password, pepper string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argonIDKey([]byte(password+pepper), salt, 32)
	return "$argon2id$v=19$m=19456,t=2,p=1$" + base64.RawStdEncoding.EncodeToString(salt) + "$" + base64.RawStdEncoding.EncodeToString(hash), nil
}
func verifyPassword(password, pepper, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false
	}
	actual := argonIDKey([]byte(password+pepper), salt, uint32(len(expected)))
	return subtleCompare(actual, expected)
}
func subtleCompare(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := range a {
		v |= a[i] ^ b[i]
	}
	return v == 0
}

func relay(ctx context.Context, db *pgxpool.Pool, brokers []string) {
	eventbus.RunOutboxRelay(ctx, db, brokers)
}
