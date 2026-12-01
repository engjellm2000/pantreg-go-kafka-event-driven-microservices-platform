package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/ids"
	"golang.org/x/oauth2"
)

const (
	oauthStateCookiePrefix = "shopclass_oauth_state_"
	facebookGraphMeURL     = "https://graph.facebook.com/v27.0/me"
)

type oauthProviderConfig struct {
	oauth           oauth2.Config
	oidcVerifier    *oidc.IDTokenVerifier
	graphMeURL      string
	appleTeamID     string
	appleKeyID      string
	applePrivateKey *ecdsa.PrivateKey
}

type oauthProfile struct {
	subject       string
	email         string
	emailVerified bool
	name          string
	firstName     string
	lastName      string
}

type oauthState struct {
	nonce        string
	codeVerifier string
	returnTo     string
}

func loadOAuthProviders(ctx context.Context, publicURL string) (map[string]oauthProviderConfig, error) {
	providers := make(map[string]oauthProviderConfig)
	callbackURL := func(provider string) string {
		return strings.TrimRight(publicURL, "/") + "/api/auth/oauth/" + provider + "/callback"
	}

	google, enabled, err := oauthCredentials("Google", "GOOGLE_OAUTH_CLIENT_ID", "GOOGLE_OAUTH_CLIENT_SECRET")
	if err != nil {
		return nil, err
	}
	if enabled {
		providers["google"] = oauthProviderConfig{
			oauth: oauth2.Config{
				ClientID: google[0], ClientSecret: google[1], RedirectURL: callbackURL("google"),
				Scopes: []string{"openid", "email", "profile"},
				Endpoint: oauth2.Endpoint{
					AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
					TokenURL: "https://oauth2.googleapis.com/token",
				},
			},
			oidcVerifier: oidc.NewVerifier("https://accounts.google.com",
				oidc.NewRemoteKeySet(ctx, "https://www.googleapis.com/oauth2/v3/certs"),
				&oidc.Config{ClientID: google[0]}),
		}
	}

	apple, enabled, err := oauthCredentials("Apple", "APPLE_SERVICE_ID", "APPLE_TEAM_ID", "APPLE_KEY_ID", "APPLE_PRIVATE_KEY_BASE64")
	if err != nil {
		return nil, err
	}
	if enabled {
		privateKey, err := parseApplePrivateKey(apple[3])
		if err != nil {
			return nil, fmt.Errorf("APPLE_PRIVATE_KEY_BASE64 is invalid: %w", err)
		}
		providers["apple"] = oauthProviderConfig{
			oauth: oauth2.Config{
				ClientID: apple[0], RedirectURL: callbackURL("apple"),
				Scopes: []string{"name", "email"},
				Endpoint: oauth2.Endpoint{
					AuthURL:  "https://appleid.apple.com/auth/authorize",
					TokenURL: "https://appleid.apple.com/auth/token",
				},
			},
			oidcVerifier: oidc.NewVerifier("https://appleid.apple.com",
				oidc.NewRemoteKeySet(ctx, "https://appleid.apple.com/auth/keys"),
				&oidc.Config{ClientID: apple[0]}),
			appleTeamID: apple[1], appleKeyID: apple[2], applePrivateKey: privateKey,
		}
	}

	facebook, enabled, err := oauthCredentials("Facebook", "FACEBOOK_APP_ID", "FACEBOOK_APP_SECRET")
	if err != nil {
		return nil, err
	}
	if enabled {
		providers["facebook"] = oauthProviderConfig{
			oauth: oauth2.Config{
				ClientID: facebook[0], ClientSecret: facebook[1], RedirectURL: callbackURL("facebook"),
				Scopes: []string{"email", "public_profile"},
				Endpoint: oauth2.Endpoint{
					AuthURL:  "https://www.facebook.com/v27.0/dialog/oauth",
					TokenURL: "https://graph.facebook.com/v27.0/oauth/access_token",
				},
			},
			graphMeURL: facebookGraphMeURL,
		}
	}
	return providers, nil
}

func oauthCredentials(provider string, keys ...string) ([]string, bool, error) {
	values := make([]string, len(keys))
	present := 0
	for i, key := range keys {
		values[i] = strings.TrimSpace(os.Getenv(key))
		if values[i] != "" {
			present++
		}
	}
	if present == 0 {
		return values, false, nil
	}
	if present != len(keys) {
		return nil, false, fmt.Errorf("%s sign-in configuration is incomplete; configure all required provider variables", provider)
	}
	return values, true, nil
}

func parseApplePrivateKey(encoded string) (*ecdsa.PrivateKey, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errors.New("expected base64-encoded Apple .p8 key")
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("expected a PEM-encoded Apple .p8 key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("could not parse Apple private key")
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok || key.Curve != elliptic.P256() {
		return nil, errors.New("Apple private key must use ES256")
	}
	return key, nil
}

func (a *app) oauthProvidersList(w http.ResponseWriter, _ *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]bool{
		"google":   a.oauthProviders["google"].oauth.ClientID != "",
		"facebook": a.oauthProviders["facebook"].oauth.ClientID != "",
		"apple":    a.oauthProviders["apple"].oauth.ClientID != "",
	})
}

func (a *app) oauthStart(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	config, ok := a.oauthProviders[provider]
	if !ok {
		httpx.Error(w, http.StatusServiceUnavailable, "this sign-in provider is not configured")
		return
	}
	state, stateHash, err := randomToken()
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not start sign-in")
		return
	}
	nonce, _, err := randomToken()
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "could not start sign-in")
		return
	}
	verifier := ""
	if provider == "google" {
		verifier, _, err = randomToken()
		if err != nil {
			httpx.Error(w, http.StatusInternalServerError, "could not start sign-in")
			return
		}
	}
	if _, err = a.db.Exec(r.Context(), "DELETE FROM oauth_states WHERE expires_at<=now() OR used_at<=now()-interval '1 day'"); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "identity service unavailable")
		return
	}
	returnTo := safeOAuthReturnPath(r.URL.Query().Get("next"))
	_, err = a.db.Exec(r.Context(), `
		INSERT INTO oauth_states(state_hash,provider,nonce,code_verifier,return_to,expires_at)
		VALUES($1,$2,$3,$4,$5,now()+interval '10 minutes')`,
		stateHash, provider, nonce, verifier, returnTo)
	if err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not start sign-in")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: oauthStateCookiePrefix + provider, Value: state,
		Path:     "/api/auth/oauth/" + provider + "/callback",
		HttpOnly: true, Secure: a.secureCookie, SameSite: http.SameSiteLaxMode,
		Expires: time.Now().Add(10 * time.Minute), MaxAge: 600,
	})
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	var options []oauth2.AuthCodeOption
	if provider == "google" {
		options = append(options, oauth2.S256ChallengeOption(verifier))
	}
	if config.oidcVerifier != nil {
		options = append(options, oauth2.SetAuthURLParam("nonce", nonce))
	}
	if provider == "apple" {
		options = append(options, oauth2.SetAuthURLParam("response_mode", "query"))
	}
	http.Redirect(w, r, config.oauth.AuthCodeURL(state, options...), http.StatusFound)
}

func (a *app) oauthCallback(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	cookieName := oauthStateCookiePrefix + provider
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: "", Path: "/api/auth/oauth/" + provider + "/callback",
		HttpOnly: true, Secure: a.secureCookie, SameSite: http.SameSiteLaxMode,
		Expires: time.Unix(0, 0), MaxAge: -1,
	})
	config, ok := a.oauthProviders[provider]
	if !ok {
		http.Redirect(w, r, a.oauthFailureURL(), http.StatusSeeOther)
		return
	}
	state := r.URL.Query().Get("state")
	stateCookie, err := r.Cookie(cookieName)
	if err != nil || len(state) > 128 || !subtleCompare([]byte(state), []byte(stateCookie.Value)) {
		http.Redirect(w, r, a.oauthFailureURL(), http.StatusSeeOther)
		return
	}
	record, err := a.consumeOAuthState(r.Context(), state, provider)
	if err != nil {
		http.Redirect(w, r, a.oauthFailureURL(), http.StatusSeeOther)
		return
	}
	if r.URL.Query().Get("error") != "" || r.URL.Query().Get("code") == "" {
		http.Redirect(w, r, a.oauthFailureURL(), http.StatusSeeOther)
		return
	}

	exchangeContext, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	oauthConfig := config.oauth
	if provider == "apple" {
		oauthConfig.ClientSecret, err = appleClientSecret(config, time.Now())
		if err != nil {
			log.Printf("Apple sign-in client secret could not be generated")
			http.Redirect(w, r, a.oauthFailureURL(), http.StatusSeeOther)
			return
		}
	}
	exchangeOptions := []oauth2.AuthCodeOption{}
	if provider == "google" {
		exchangeOptions = append(exchangeOptions, oauth2.VerifierOption(record.codeVerifier))
	}
	token, err := oauthConfig.Exchange(exchangeContext, r.URL.Query().Get("code"), exchangeOptions...)
	if err != nil {
		log.Printf("OAuth code exchange failed for %s", provider)
		http.Redirect(w, r, a.oauthFailureURL(), http.StatusSeeOther)
		return
	}
	profile, err := a.oauthProfile(exchangeContext, provider, config, token, record.nonce, r.URL.Query().Get("user"))
	if err != nil {
		log.Printf("OAuth identity validation failed for %s", provider)
		http.Redirect(w, r, a.oauthFailureURL(), http.StatusSeeOther)
		return
	}
	if err = a.createOAuthSession(r.Context(), w, provider, profile); err != nil {
		log.Printf("OAuth account sign-in failed for %s", provider)
		target := a.oauthFailureURL()
		if errors.Is(err, errAccountLinkRequired) {
			target = strings.TrimRight(a.publicURL, "/") + "/login?oauth=link_required"
		}
		if errors.Is(err, errMFARequired) {
			target = strings.TrimRight(a.publicURL, "/") + "/login?oauth=mfa_required"
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, a.publicURL+safeOAuthReturnPath(record.returnTo), http.StatusSeeOther)
}

func (a *app) consumeOAuthState(ctx context.Context, state, provider string) (oauthState, error) {
	var record oauthState
	sum := sha256.Sum256([]byte(state))
	err := a.db.QueryRow(ctx, `
		UPDATE oauth_states SET used_at=now()
		WHERE state_hash=$1 AND provider=$2 AND used_at IS NULL AND expires_at>now()
		RETURNING nonce,code_verifier,return_to`, sum[:], provider).
		Scan(&record.nonce, &record.codeVerifier, &record.returnTo)
	return record, err
}

func (a *app) oauthProfile(ctx context.Context, provider string, config oauthProviderConfig, token *oauth2.Token, nonce, appleUser string) (oauthProfile, error) {
	if config.oidcVerifier != nil {
		rawIDToken, ok := token.Extra("id_token").(string)
		if !ok || rawIDToken == "" {
			return oauthProfile{}, errors.New("provider response did not include an identity token")
		}
		idToken, err := config.oidcVerifier.Verify(ctx, rawIDToken)
		if err != nil {
			return oauthProfile{}, errors.New("provider identity token could not be verified")
		}
		var claims struct {
			Subject       string          `json:"sub"`
			Email         string          `json:"email"`
			EmailVerified json.RawMessage `json:"email_verified"`
			Name          string          `json:"name"`
			GivenName     string          `json:"given_name"`
			FamilyName    string          `json:"family_name"`
			Nonce         string          `json:"nonce"`
		}
		if err = idToken.Claims(&claims); err != nil || claims.Subject == "" || !subtleCompare([]byte(claims.Nonce), []byte(nonce)) {
			return oauthProfile{}, errors.New("provider identity claims are invalid")
		}
		profile := oauthProfile{
			subject: claims.Subject, email: claims.Email, emailVerified: verifiedClaim(claims.EmailVerified),
			name: claims.Name, firstName: claims.GivenName, lastName: claims.FamilyName,
		}
		if provider == "apple" && appleUser != "" {
			var user struct {
				Name struct {
					FirstName string `json:"firstName"`
					LastName  string `json:"lastName"`
				} `json:"name"`
			}
			if json.Unmarshal([]byte(appleUser), &user) == nil {
				if profile.firstName == "" {
					profile.firstName = user.Name.FirstName
				}
				if profile.lastName == "" {
					profile.lastName = user.Name.LastName
				}
			}
		}
		return profile, nil
	}
	return fetchFacebookProfile(ctx, config, token)
}

func verifiedClaim(raw json.RawMessage) bool {
	var value bool
	if json.Unmarshal(raw, &value) == nil {
		return value
	}
	var text string
	return json.Unmarshal(raw, &text) == nil && strings.EqualFold(text, "true")
}

func fetchFacebookProfile(ctx context.Context, config oauthProviderConfig, token *oauth2.Token) (oauthProfile, error) {
	endpoint, err := url.Parse(config.graphMeURL)
	if err != nil {
		return oauthProfile{}, errors.New("Facebook profile endpoint is invalid")
	}
	query := endpoint.Query()
	query.Set("fields", "id,name,email,first_name,last_name")
	proof := hmac.New(sha256.New, []byte(config.oauth.ClientSecret))
	proof.Write([]byte(token.AccessToken))
	query.Set("appsecret_proof", hex.EncodeToString(proof.Sum(nil)))
	endpoint.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return oauthProfile{}, errors.New("could not request Facebook profile")
	}
	request.Header.Set("Authorization", "Bearer "+token.AccessToken)
	request.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 8 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return oauthProfile{}, errors.New("Facebook profile request failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return oauthProfile{}, errors.New("Facebook profile request was rejected")
	}
	var user struct {
		ID        string `json:"id"`
		Email     string `json:"email"`
		Name      string `json:"name"`
		FirstName string `json:"first_name"`
		LastName  string `json:"last_name"`
	}
	if err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&user); err != nil || user.ID == "" {
		return oauthProfile{}, errors.New("Facebook profile response is invalid")
	}
	return oauthProfile{
		subject: user.ID, email: user.Email, emailVerified: user.Email != "",
		name: user.Name, firstName: user.FirstName, lastName: user.LastName,
	}, nil
}

func (a *app) createOAuthSession(ctx context.Context, w http.ResponseWriter, provider string, profile oauthProfile) error {
	if profile.subject == "" || len(profile.subject) > 255 {
		return errors.New("provider subject is invalid")
	}
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", "oauth:"+provider+":"+profile.subject); err != nil {
		return err
	}
	var user userResponse
	err = tx.QueryRow(ctx, `
		SELECT u.id,u.email,u.display_name
		FROM oauth_identities oi JOIN users u ON u.id=oi.user_id
		WHERE oi.provider=$1 AND oi.subject=$2`, provider, profile.subject).
		Scan(&user.ID, &user.Email, &user.DisplayName)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		if !profile.emailVerified {
			return errors.New("provider email is not verified")
		}
		email, emailErr := normalizedEmail(profile.email)
		if emailErr != nil {
			return errors.New("provider email is invalid")
		}
		if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", "email:"+email); err != nil {
			return err
		}
		var existingVerified bool
		err = tx.QueryRow(ctx, "SELECT id,email,display_name,verified_at IS NOT NULL FROM users WHERE email=$1 FOR UPDATE", email).
			Scan(&user.ID, &user.Email, &user.DisplayName, &existingVerified)
		if errors.Is(err, pgx.ErrNoRows) {
			firstName, lastName := oauthNames(profile, email)
			user = userResponse{ID: ids.New(), Email: email, DisplayName: strings.TrimSpace(firstName + " " + lastName)}
			if user.DisplayName == "" {
				user.DisplayName = email
			}
			randomPassword, _, randomErr := randomToken()
			if randomErr != nil {
				return randomErr
			}
			passwordHash, hashErr := hashPassword(randomPassword, a.pepper)
			if hashErr != nil {
				return hashErr
			}
			if _, err = tx.Exec(ctx, `
				INSERT INTO users(id,email,display_name,password_hash,verified_at,password_set)
				VALUES($1,$2,$3,$4,now(),FALSE)`, user.ID, user.Email, user.DisplayName, passwordHash); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "INSERT INTO user_profiles(user_id,first_name,last_name) VALUES($1,$2,$3)", user.ID, firstName, lastName); err != nil {
				return err
			}
		} else if err != nil {
			return err
		} else {
			if !linkingAllowed(provider) {
				// Facebook does not assert email verification, so it may
				// not attach itself to an existing account.
				return errAccountLinkRequired
			}
			if !existingVerified {
				// Account pre-hijacking defence: an unverified account may
				// have been registered by someone else with this email. The
				// provider has now proven ownership, so discard the unproven
				// password and every existing session before linking.
				randomPassword, _, randomErr := randomToken()
				if randomErr != nil {
					return randomErr
				}
				passwordHash, hashErr := hashPassword(randomPassword, a.pepper)
				if hashErr != nil {
					return hashErr
				}
				if _, err = tx.Exec(ctx, "UPDATE users SET password_hash=$2 WHERE id=$1", user.ID, passwordHash); err != nil {
					return err
				}
				if _, err = tx.Exec(ctx, "UPDATE sessions SET revoked_at=now() WHERE user_id=$1 AND revoked_at IS NULL", user.ID); err != nil {
					return err
				}
			}
			if _, err = tx.Exec(ctx, "UPDATE users SET verified_at=COALESCE(verified_at,now()) WHERE id=$1", user.ID); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, "INSERT INTO user_roles(user_id,role_name) VALUES($1,'CUSTOMER') ON CONFLICT DO NOTHING", user.ID); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO oauth_identities(provider,subject,user_id) VALUES($1,$2,$3)", provider, profile.subject, user.ID); err != nil {
			return err
		}
	}

	var mfaOn bool
	if err := tx.QueryRow(ctx, `SELECT mfa_secret_sealed IS NOT NULL FROM users WHERE id=$1`, user.ID).Scan(&mfaOn); err != nil {
		return err
	}
	if mfaOn {
		return errMFARequired
	}
	sessionToken, sessionHash, err := randomToken()
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `
		INSERT INTO sessions(id,user_id,token_hash,expires_at)
		VALUES($1,$2,$3,now()+interval '7 days')`, ids.New(), user.ID, sessionHash); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	a.writeCookie(w, sessionToken, time.Now().Add(7*24*time.Hour))
	return nil
}

var errAccountLinkRequired = errors.New("existing account must sign in with its password before linking this provider")

var errMFARequired = errors.New("account requires multi-factor sign-in with password and code")

// linkingAllowed reports whether a provider's email claim is strong enough to
// attach the provider to an existing account automatically. Google and Apple
// sign an email_verified claim; Facebook does not.
func linkingAllowed(provider string) bool {
	return provider == "google" || provider == "apple"
}

func oauthNames(profile oauthProfile, email string) (string, string) {
	firstName := cleanOAuthName(profile.firstName)
	lastName := cleanOAuthName(profile.lastName)
	if firstName == "" || lastName == "" {
		parts := strings.Fields(cleanOAuthName(profile.name))
		if firstName == "" && len(parts) > 0 {
			firstName = parts[0]
		}
		if lastName == "" && len(parts) > 1 {
			lastName = strings.Join(parts[1:], " ")
		}
	}
	if firstName == "" {
		firstName = cleanOAuthName(strings.SplitN(email, "@", 2)[0])
	}
	return firstName, lastName
}

func cleanOAuthName(value string) string {
	value = strings.TrimSpace(strings.Map(func(char rune) rune {
		if unicode.IsControl(char) {
			return -1
		}
		return char
	}, value))
	for len(value) > 100 {
		_, size := utf8.DecodeLastRuneInString(value)
		value = value[:len(value)-size]
	}
	return strings.TrimSpace(value)
}

func (a *app) oauthFailureURL() string {
	return strings.TrimRight(a.publicURL, "/") + "/login?oauth=failed"
}

func safeOAuthReturnPath(value string) string {
	if value == "" || !strings.HasPrefix(value, "/") || strings.HasPrefix(value, "//") || strings.ContainsAny(value, "\\\r\n") {
		return "/account"
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || !strings.HasPrefix(parsed.Path, "/") {
		return "/account"
	}
	return parsed.String()
}

func appleClientSecret(config oauthProviderConfig, now time.Time) (string, error) {
	if config.applePrivateKey == nil || config.appleTeamID == "" || config.appleKeyID == "" || config.oauth.ClientID == "" {
		return "", errors.New("Apple client secret configuration is incomplete")
	}
	header, err := json.Marshal(map[string]string{"alg": "ES256", "kid": config.appleKeyID, "typ": "JWT"})
	if err != nil {
		return "", err
	}
	claims, err := json.Marshal(map[string]any{
		"iss": config.appleTeamID, "iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
		"aud": "https://appleid.apple.com", "sub": config.oauth.ClientID,
	})
	if err != nil {
		return "", err
	}
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(unsigned))
	r, s, err := ecdsa.Sign(rand.Reader, config.applePrivateKey, digest[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}
