package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/audit"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/ids"
	"github.com/shopclass/commerce/platform/staff"
)

// queueEmail writes a transactional email request to the outbox.
func (a *app) queueEmail(ctx context.Context, tx pgx.Tx, key, recipient, subject, body string) error {
	event := contracts.NewEvent(ctx, contracts.EmailRequested, "identity", "user", key, ids.New(), "",
		contracts.EmailRequestedData{Recipient: recipient, Subject: subject, Body: body}, time.Now().UTC())
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)",
		event.ID, "commerce.notifications.v1", event.Key, payload, event.OccurredAt)
	return err
}

// queueCustomerVerified announces a newly verified account (pricing answers
// it with the first-order coupon), in the verification transaction.
func queueCustomerVerified(ctx context.Context, tx pgx.Tx, customerID, email string, offersOptIn bool) error {
	now := time.Now().UTC()
	if err := queueIdentityEvent(ctx, tx, contracts.NewEvent(ctx, contracts.CustomerVerified, "identity", "user", customerID, ids.New(), "",
		contracts.CustomerVerifiedData{CustomerID: customerID, Email: email, OffersOptIn: offersOptIn}, now)); err != nil {
		return err
	}
	return queuePreferencesChanged(ctx, tx, customerID, offersOptIn, now)
}

// queuePreferencesChanged tells the services that send offer emails (cart,
// pricing) about the account's consent; the latest ChangedAt wins.
func queuePreferencesChanged(ctx context.Context, tx pgx.Tx, customerID string, offersOptIn bool, at time.Time) error {
	return queueIdentityEvent(ctx, tx, contracts.NewEvent(ctx, contracts.CustomerPreferencesChanged, "identity", "user", customerID, ids.New(), "",
		contracts.CustomerPreferencesChangedData{CustomerID: customerID, OffersOptIn: offersOptIn, ChangedAt: at}, at))
}

func queueIdentityEvent[T any](ctx context.Context, tx pgx.Tx, event contracts.Event[T]) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)",
		event.ID, "commerce.identity.v1", event.Key, payload, event.OccurredAt)
	return err
}

type preferences struct {
	OffersOptIn bool `json:"offersOptIn"`
}

// getPreferences returns the signed-in account's email preferences.
func (a *app) getPreferences(w http.ResponseWriter, r *http.Request) {
	u, _, err := a.current(r)
	if err != nil {
		status, message := sessionLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	var p preferences
	if err := a.db.QueryRow(r.Context(), "SELECT offers_opt_in FROM users WHERE id=$1", u.ID).Scan(&p.OffersOptIn); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not load preferences")
		return
	}
	httpx.JSON(w, http.StatusOK, p)
}

// updatePreferences changes the "email me offers" consent and announces it.
func (a *app) updatePreferences(w http.ResponseWriter, r *http.Request) {
	u, _, err := a.current(r)
	if err != nil {
		status, message := sessionLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	var q struct {
		OffersOptIn *bool `json:"offersOptIn"`
	}
	if decodeJSON(w, r, &q) != nil || q.OffersOptIn == nil {
		httpx.Error(w, http.StatusBadRequest, "offersOptIn is required")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "identity service unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	var changedAt time.Time
	var verified bool
	if err := tx.QueryRow(r.Context(), `UPDATE users SET offers_opt_in=$2,offers_updated_at=clock_timestamp()
		WHERE id=$1 RETURNING offers_updated_at,verified_at IS NOT NULL`, u.ID, *q.OffersOptIn).Scan(&changedAt, &verified); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not save preferences")
		return
	}
	// Unverified accounts announce their choice when they verify.
	if verified {
		if err := queuePreferencesChanged(r.Context(), tx, u.ID, *q.OffersOptIn, changedAt.UTC()); err != nil {
			httpx.Error(w, http.StatusServiceUnavailable, "could not save preferences")
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not save preferences")
		return
	}
	httpx.JSON(w, http.StatusOK, preferences{OffersOptIn: *q.OffersOptIn})
}

func (a *app) acceptedResponse(w http.ResponseWriter, extra map[string]any) {
	response := map[string]any{"status": "accepted"}
	for key, value := range extra {
		response[key] = value
	}
	httpx.JSON(w, http.StatusAccepted, response)
}

// forgotPassword emails a one-hour, single-use reset link. The response never
// reveals whether the email has an account.
func (a *app) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Email string `json:"email"`
	}
	if decodeJSON(w, r, &q) != nil {
		httpx.Error(w, 400, "email is required")
		return
	}
	email, err := normalizedEmail(q.Email)
	if err != nil {
		a.acceptedResponse(w, nil)
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	var userID string
	err = tx.QueryRow(r.Context(), `SELECT id FROM users WHERE email=$1 AND deleted_at IS NULL`, email).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		a.acceptedResponse(w, nil)
		return
	}
	if err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	token, tokenHash, err := randomToken()
	if err != nil {
		httpx.Error(w, 500, "could not create reset link")
		return
	}
	// One outstanding link per user.
	if _, err := tx.Exec(r.Context(), `UPDATE password_reset_tokens SET used_at=now() WHERE user_id=$1 AND used_at IS NULL`, userID); err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	if _, err := tx.Exec(r.Context(), `INSERT INTO password_reset_tokens(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '1 hour')`,
		tokenHash, userID); err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	if err := a.queueEmail(r.Context(), tx, userID, email, "Rivendos fjalëkalimin | Pantreg",
		"Kërkove të rivendosësh fjalëkalimin. Lidhja vlen 1 orë dhe përdoret vetëm një herë:\n"+
			a.publicURL+"/reset-password?token="+token+"\n\nNëse nuk e kërkove ti, injoroje këtë email."); err != nil {
		httpx.Error(w, 503, "could not queue reset email")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	var extra map[string]any
	if a.exposeDevTokens {
		extra = map[string]any{"resetToken": token}
	}
	a.acceptedResponse(w, extra)
}

// resetPassword sets a new password from a reset token, verifies the email
// (the link proved ownership) and signs out every session.
func (a *app) resetPassword(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Token       string `json:"token"`
		NewPassword string `json:"newPassword"`
	}
	if decodeJSON(w, r, &q) != nil || q.Token == "" || len(q.NewPassword) < 12 || len(q.NewPassword) > 128 {
		httpx.Error(w, 400, "a reset token and a password of 12 to 128 characters are required")
		return
	}
	sum := sha256.Sum256([]byte(q.Token))
	hash, err := hashPassword(q.NewPassword, a.pepper)
	if err != nil {
		httpx.Error(w, 500, "could not protect password")
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	var userID string
	err = tx.QueryRow(r.Context(), `UPDATE password_reset_tokens SET used_at=now()
		WHERE token_hash=$1 AND used_at IS NULL AND expires_at>now() RETURNING user_id`, sum[:]).Scan(&userID)
	if err != nil {
		httpx.Error(w, 400, "reset link is invalid or expired")
		return
	}
	if _, err := tx.Exec(r.Context(), `UPDATE users SET password_hash=$2,password_set=TRUE,verified_at=COALESCE(verified_at,now())
		WHERE id=$1 AND deleted_at IS NULL`, userID, hash); err != nil {
		httpx.Error(w, 503, "could not update password")
		return
	}
	if _, err := tx.Exec(r.Context(), `UPDATE sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, userID); err != nil {
		httpx.Error(w, 503, "could not sign out sessions")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 503, "could not update password")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "password_reset"})
}

// resendVerification sends a fresh verification link to an unverified
// account. The response is the same whether or not the account exists.
func (a *app) resendVerification(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Email string `json:"email"`
	}
	if decodeJSON(w, r, &q) != nil {
		httpx.Error(w, 400, "email is required")
		return
	}
	email, err := normalizedEmail(q.Email)
	if err != nil {
		a.acceptedResponse(w, nil)
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	var userID string
	err = tx.QueryRow(r.Context(), `SELECT id FROM users WHERE email=$1 AND verified_at IS NULL AND deleted_at IS NULL`, email).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		a.acceptedResponse(w, nil)
		return
	}
	if err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	token, tokenHash, err := randomToken()
	if err != nil {
		httpx.Error(w, 500, "could not create verification")
		return
	}
	if _, err := tx.Exec(r.Context(), `INSERT INTO verification_tokens(token_hash,user_id,expires_at) VALUES($1,$2,now()+interval '24 hours')`,
		tokenHash, userID); err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	if err := a.queueEmail(r.Context(), tx, userID, email, "Verifiko emailin tënd në Pantreg",
		"Verifiko emailin: "+a.publicURL+"/verify?token="+token); err != nil {
		httpx.Error(w, 503, "could not queue verification email")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	var extra map[string]any
	if a.exposeDevTokens {
		extra = map[string]any{"verificationToken": token}
	}
	a.acceptedResponse(w, extra)
}

// exportAccount returns the personal data this service holds (GDPR / Law
// 06/L-082 access request). Orders and invoices are exported from their pages.
func (a *app) exportAccount(w http.ResponseWriter, r *http.Request) {
	u, _, err := a.current(r)
	if err != nil {
		status, message := sessionLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	export := map[string]any{"generatedAt": time.Now().UTC()}
	var profile profileResponse
	var createdAt time.Time
	var verifiedAt *time.Time
	if err := a.db.QueryRow(r.Context(), `SELECT u.email,p.first_name,p.last_name,COALESCE(to_char(p.birth_date,'YYYY-MM-DD'),''),
		p.gender,p.phone,u.display_name,u.created_at,u.verified_at FROM users u JOIN user_profiles p ON p.user_id=u.id WHERE u.id=$1`, u.ID).
		Scan(&profile.Email, &profile.FirstName, &profile.LastName, &profile.BirthDate, &profile.Gender, &profile.Phone,
			&profile.DisplayName, &createdAt, &verifiedAt); err != nil {
		httpx.Error(w, 503, "could not export account")
		return
	}
	export["profile"] = profile
	export["account"] = map[string]any{"id": u.ID, "createdAt": createdAt, "verifiedAt": verifiedAt}
	collect := func(query string, scan func(pgx.Rows) (any, error)) []any {
		out := []any{}
		rows, err := a.db.Query(r.Context(), query, u.ID)
		if err != nil {
			return out
		}
		defer rows.Close()
		for rows.Next() {
			if item, err := scan(rows); err == nil {
				out = append(out, item)
			}
		}
		return out
	}
	export["addresses"] = collect(`SELECT label,recipient,phone,street,city,postal_code,note FROM customer_addresses WHERE user_id=$1`,
		func(rows pgx.Rows) (any, error) {
			var label, recipient, phone, street, city, postal, note string
			err := rows.Scan(&label, &recipient, &phone, &street, &city, &postal, &note)
			return map[string]string{"label": label, "recipient": recipient, "phone": phone, "street": street, "city": city,
				"postalCode": postal, "note": note}, err
		})
	export["roles"] = collect(`SELECT role_name FROM user_roles WHERE user_id=$1`, func(rows pgx.Rows) (any, error) {
		var role string
		return role, rows.Scan(&role)
	})
	export["linkedProviders"] = collect(`SELECT provider FROM oauth_identities WHERE user_id=$1`, func(rows pgx.Rows) (any, error) {
		var provider string
		return provider, rows.Scan(&provider)
	})
	export["sessions"] = collect(`SELECT created_at,expires_at,revoked_at IS NOT NULL FROM sessions WHERE user_id=$1 ORDER BY created_at DESC`,
		func(rows pgx.Rows) (any, error) {
			var created, expires time.Time
			var revoked bool
			err := rows.Scan(&created, &expires, &revoked)
			return map[string]any{"createdAt": created, "expiresAt": expires, "revoked": revoked}, err
		})
	w.Header().Set("Content-Disposition", `attachment; filename="shopclass-account-export.json"`)
	httpx.JSON(w, http.StatusOK, export)
}

// deleteAccount anonymises the account. Accounts with a password must confirm
// it; social-only accounts confirm with the literal "DELETE". Order and
// invoice records are kept (tax retention) but are no longer linked to a
// usable identity.
func (a *app) deleteAccount(w http.ResponseWriter, r *http.Request) {
	u, _, err := a.current(r)
	if err != nil {
		status, message := sessionLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	var q struct {
		Password string `json:"password"`
		Confirm  string `json:"confirm"`
	}
	if decodeJSON(w, r, &q) != nil || q.Confirm != "DELETE" {
		httpx.Error(w, 400, `confirm must be "DELETE"`)
		return
	}
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	var hash string
	var passwordSet bool
	if err := tx.QueryRow(r.Context(), `SELECT password_hash,password_set FROM users WHERE id=$1 FOR UPDATE`, u.ID).Scan(&hash, &passwordSet); err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	if passwordSet && !verifyPassword(q.Password, a.pepper, hash) {
		httpx.Error(w, http.StatusUnauthorized, "current password is incorrect")
		return
	}
	var superAdmins int
	_ = tx.QueryRow(r.Context(), `SELECT count(*) FROM user_roles WHERE role_name='SUPER_ADMIN' AND user_id<>$1`, u.ID).Scan(&superAdmins)
	var isSuper bool
	_ = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM user_roles WHERE user_id=$1 AND role_name='SUPER_ADMIN')`, u.ID).Scan(&isSuper)
	if isSuper && superAdmins == 0 {
		httpx.Error(w, http.StatusConflict, "the last super administrator cannot delete their account")
		return
	}
	randomPassword, _, err := randomToken()
	if err != nil {
		httpx.Error(w, 500, "could not delete account")
		return
	}
	scrambled, err := hashPassword(randomPassword, a.pepper)
	if err != nil {
		httpx.Error(w, 500, "could not delete account")
		return
	}
	statements := []string{
		`UPDATE users SET email='deleted+'||id||'@deleted.invalid',display_name='Përdorues i fshirë',password_hash=$2,
			password_set=FALSE,mfa_secret_sealed=NULL,mfa_pending_sealed=NULL,offers_opt_in=FALSE,offers_updated_at=now(),deleted_at=now() WHERE id=$1`,
		`UPDATE user_profiles SET first_name='',last_name='',birth_date=NULL,gender='',phone='',updated_at=now() WHERE user_id=$1`,
		`DELETE FROM customer_addresses WHERE user_id=$1`,
		`DELETE FROM oauth_identities WHERE user_id=$1`,
		`DELETE FROM user_roles WHERE user_id=$1`,
		`UPDATE sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`,
		`UPDATE password_reset_tokens SET used_at=now() WHERE user_id=$1 AND used_at IS NULL`,
	}
	for i, statement := range statements {
		args := []any{u.ID}
		if i == 0 {
			args = append(args, scrambled)
		}
		if _, err := tx.Exec(r.Context(), statement, args...); err != nil {
			httpx.Error(w, 503, "could not delete account")
			return
		}
	}
	// A deleted account receives no more offer emails from any service.
	if err := queuePreferencesChanged(r.Context(), tx, u.ID, false, time.Now().UTC()); err != nil {
		httpx.Error(w, 503, "could not delete account")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 503, "could not delete account")
		return
	}
	a.writeCookie(w, "", time.Unix(0, 0))
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// ---- MFA ----

func (a *app) mfaSetup(w http.ResponseWriter, r *http.Request) {
	u, _, err := a.current(r)
	if err != nil {
		status, message := sessionLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	secret, err := newTOTPSecret()
	if err != nil {
		httpx.Error(w, 500, "could not create MFA secret")
		return
	}
	sealed, err := sealSecret(a.pepper, secret)
	if err != nil {
		httpx.Error(w, 500, "could not protect MFA secret")
		return
	}
	if _, err := a.db.Exec(r.Context(), `UPDATE users SET mfa_pending_sealed=$2 WHERE id=$1`, u.ID, sealed); err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"secret": secret, "otpauthUrl": otpauthURL(secret, u.Email)})
}

func (a *app) mfaEnable(w http.ResponseWriter, r *http.Request) {
	u, _, err := a.current(r)
	if err != nil {
		status, message := sessionLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	var q struct {
		Code string `json:"code"`
	}
	if decodeJSON(w, r, &q) != nil {
		httpx.Error(w, 400, "code is required")
		return
	}
	var pending *string
	if err := a.db.QueryRow(r.Context(), `SELECT mfa_pending_sealed FROM users WHERE id=$1`, u.ID).Scan(&pending); err != nil || pending == nil {
		httpx.Error(w, http.StatusConflict, "start MFA setup first")
		return
	}
	secret, err := openSecret(a.pepper, *pending)
	if err != nil {
		httpx.Error(w, 500, "could not read MFA secret")
		return
	}
	step := verifyTOTP(secret, q.Code, time.Now(), -1)
	if step < 0 {
		httpx.Error(w, 400, "the code is not valid; check the time on your device")
		return
	}
	if _, err := a.db.Exec(r.Context(), `UPDATE users SET mfa_secret_sealed=mfa_pending_sealed,mfa_pending_sealed=NULL,
		mfa_last_step=$2,mfa_enabled_at=now() WHERE id=$1`, u.ID, step); err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "mfa_enabled"})
}

func (a *app) mfaDisable(w http.ResponseWriter, r *http.Request) {
	u, _, err := a.current(r)
	if err != nil {
		status, message := sessionLookupError(err)
		httpx.Error(w, status, message)
		return
	}
	var q struct {
		Code string `json:"code"`
	}
	if decodeJSON(w, r, &q) != nil {
		httpx.Error(w, 400, "code is required")
		return
	}
	if ok, err := a.checkMFA(r.Context(), u.ID, q.Code); err != nil || !ok {
		httpx.Error(w, http.StatusUnauthorized, "the code is not valid")
		return
	}
	if _, err := a.db.Exec(r.Context(), `UPDATE users SET mfa_secret_sealed=NULL,mfa_enabled_at=NULL WHERE id=$1`, u.ID); err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "mfa_disabled"})
}

// checkMFA verifies a code for an MFA-enabled user and consumes its time step.
func (a *app) checkMFA(ctx context.Context, userID, code string) (bool, error) {
	var sealed *string
	var lastStep int64
	if err := a.db.QueryRow(ctx, `SELECT mfa_secret_sealed,mfa_last_step FROM users WHERE id=$1`, userID).Scan(&sealed, &lastStep); err != nil {
		return false, err
	}
	if sealed == nil {
		return true, nil
	}
	secret, err := openSecret(a.pepper, *sealed)
	if err != nil {
		return false, err
	}
	step := verifyTOTP(secret, code, time.Now(), lastStep)
	if step < 0 {
		return false, nil
	}
	tag, err := a.db.Exec(ctx, `UPDATE users SET mfa_last_step=$2 WHERE id=$1 AND mfa_last_step<$2`, userID, step)
	return err == nil && tag.RowsAffected() == 1, err
}

func (a *app) mfaEnabled(ctx context.Context, userID string) bool {
	var enabled bool
	_ = a.db.QueryRow(ctx, `SELECT mfa_secret_sealed IS NOT NULL FROM users WHERE id=$1`, userID).Scan(&enabled)
	return enabled
}

func requireAdminMFA() bool {
	return os.Getenv("IDENTITY_REQUIRE_ADMIN_MFA") == "true"
}

// ---- role administration ----

var grantableRoles = map[string]bool{
	"CUSTOMER": true, "SUPPORT_AGENT": true, "FINANCE_AGENT": true, "WAREHOUSE_AGENT": true, "ADMIN": true, "SUPER_ADMIN": true,
}

// canGrant: admins manage staff roles; only super admins manage admin roles.
func canGrant(actorRole, role string) bool {
	if !grantableRoles[role] {
		return false
	}
	if role == "ADMIN" || role == "SUPER_ADMIN" {
		return actorRole == "SUPER_ADMIN"
	}
	return actorRole == "ADMIN" || actorRole == "SUPER_ADMIN"
}

func (a *app) adminFindUser(w http.ResponseWriter, r *http.Request) {
	if !staff.Require(w, r, staff.StaffManage) {
		return
	}
	email, err := normalizedEmail(r.URL.Query().Get("email"))
	if err != nil {
		httpx.Error(w, 400, "a valid email is required")
		return
	}
	var id, displayName string
	var verified, mfa bool
	if err := a.db.QueryRow(r.Context(), `SELECT id,display_name,verified_at IS NOT NULL,mfa_secret_sealed IS NOT NULL
		FROM users WHERE email=$1 AND deleted_at IS NULL`, email).Scan(&id, &displayName, &verified, &mfa); err != nil {
		httpx.Error(w, 404, "user not found")
		return
	}
	roles := []string{}
	rows, err := a.db.Query(r.Context(), `SELECT role_name FROM user_roles WHERE user_id=$1 ORDER BY role_name`, id)
	if err == nil {
		for rows.Next() {
			var role string
			if rows.Scan(&role) == nil {
				roles = append(roles, role)
			}
		}
		rows.Close()
	}
	httpx.JSON(w, 200, map[string]any{"id": id, "email": email, "displayName": displayName, "verified": verified,
		"mfaEnabled": mfa, "roles": roles})
}

func (a *app) adminChangeRole(w http.ResponseWriter, r *http.Request, grant bool) {
	actorRole, actorID := r.Header.Get("X-Principal-Role"), r.Header.Get("X-Customer-ID")
	role := strings.ToUpper(strings.TrimSpace(r.PathValue("role")))
	if !grant {
		role = strings.ToUpper(strings.TrimSpace(r.PathValue("role")))
	} else {
		var q struct {
			Role string `json:"role"`
		}
		if decodeJSON(w, r, &q) != nil {
			httpx.Error(w, 400, "role is required")
			return
		}
		role = strings.ToUpper(strings.TrimSpace(q.Role))
	}
	if actorID == "" || !canGrant(actorRole, role) {
		httpx.Error(w, http.StatusForbidden, "your role cannot manage this role")
		return
	}
	targetID := r.PathValue("id")
	tx, err := a.db.Begin(r.Context())
	if err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	defer tx.Rollback(r.Context())
	if _, err := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtext('user_roles'))`); err != nil {
		httpx.Error(w, 503, "identity service unavailable")
		return
	}
	var exists bool
	if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1 AND deleted_at IS NULL)`, targetID).Scan(&exists); err != nil || !exists {
		httpx.Error(w, 404, "user not found")
		return
	}
	var tag interface{ RowsAffected() int64 }
	if grant {
		tag, err = tx.Exec(r.Context(), `INSERT INTO user_roles(user_id,role_name) VALUES($1,$2) ON CONFLICT DO NOTHING`, targetID, role)
	} else {
		if role == "SUPER_ADMIN" {
			var others int
			if err := tx.QueryRow(r.Context(), `SELECT count(*) FROM user_roles WHERE role_name='SUPER_ADMIN' AND user_id<>$1`, targetID).Scan(&others); err != nil || others == 0 {
				httpx.Error(w, http.StatusConflict, "the last super administrator cannot be removed")
				return
			}
		}
		tag, err = tx.Exec(r.Context(), `DELETE FROM user_roles WHERE user_id=$1 AND role_name=$2`, targetID, role)
	}
	if err != nil {
		httpx.Error(w, 503, "could not change role")
		return
	}
	action := "REVOKE"
	if grant {
		action = "GRANT"
	}
	if tag.RowsAffected() > 0 {
		if _, err := tx.Exec(r.Context(), `INSERT INTO role_audit(id,actor_id,target_user_id,role_name,action) VALUES($1,$2,$3,$4,$5)`,
			ids.New(), actorID, targetID, role, action); err != nil {
			httpx.Error(w, 503, "could not audit role change")
			return
		}
		if err := audit.Record(r.Context(), tx, r, "identity", "role."+strings.ToLower(action), "user", targetID, role); err != nil {
			httpx.Error(w, 503, "could not record the activity log")
			return
		}
		if !grant {
			// Removing a role takes effect at once: end the user's sessions.
			if _, err := tx.Exec(r.Context(), `UPDATE sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL`, targetID); err != nil {
				httpx.Error(w, 503, "could not revoke sessions")
				return
			}
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		httpx.Error(w, 503, "could not change role")
		return
	}
	httpx.JSON(w, 200, map[string]string{"userId": targetID, "role": role, "action": action})
}

func (a *app) adminGrantRole(w http.ResponseWriter, r *http.Request)  { a.adminChangeRole(w, r, true) }
func (a *app) adminRevokeRole(w http.ResponseWriter, r *http.Request) { a.adminChangeRole(w, r, false) }
