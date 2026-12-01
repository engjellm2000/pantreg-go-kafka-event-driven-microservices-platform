package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestSessionLookupError(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		wantStatus  int
		wantMessage string
	}{
		{"missing cookie", http.ErrNoCookie, http.StatusUnauthorized, "not signed in"},
		{"expired or revoked session", pgx.ErrNoRows, http.StatusUnauthorized, "not signed in"},
		{"database failure", errors.New("connection refused"), http.StatusServiceUnavailable, "identity service unavailable"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			status, message := sessionLookupError(test.err)
			if status != test.wantStatus || message != test.wantMessage {
				t.Fatalf("sessionLookupError() = (%d, %q); want (%d, %q)",
					status, message, test.wantStatus, test.wantMessage)
			}
		})
	}
}

func TestUserResponseUsesLowerCamelCaseJSON(t *testing.T) {
	raw, err := json.Marshal(userResponse{ID: "customer-1", Email: "user@example.test", DisplayName: "Test User"})
	if err != nil {
		t.Fatal(err)
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"id", "email", "displayName"} {
		if _, ok := fields[field]; !ok {
			t.Errorf("user response is missing %q: %s", field, raw)
		}
	}
}

func TestRegisterRequestDecodesSeparateNames(t *testing.T) {
	var request registerRequest
	if err := json.Unmarshal([]byte(`{"email":"buyer@example.test","password":"long-enough-password","firstName":"Engjëll","lastName":"Mustafa"}`), &request); err != nil {
		t.Fatal(err)
	}
	if request.FirstName != "Engjëll" || request.LastName != "Mustafa" {
		t.Fatalf("register names decoded as %q %q", request.FirstName, request.LastName)
	}
}

func TestPasswordHashRoundTrip(t *testing.T) {
	hash, err := hashPassword("a long enough test password", "server-pepper")
	if err != nil {
		t.Fatal(err)
	}
	if !verifyPassword("a long enough test password", "server-pepper", hash) {
		t.Fatal("correct password was rejected")
	}
	if verifyPassword("not the password", "server-pepper", hash) {
		t.Fatal("incorrect password was accepted")
	}
	if verifyPassword("a long enough test password", "other-pepper", hash) {
		t.Fatal("incorrect pepper was accepted")
	}
}

func TestNormalizedEmail(t *testing.T) {
	email, err := normalizedEmail("User@Example.COM")
	if err != nil || email != "user@example.com" {
		t.Fatalf("normalization failed: %q, %v", email, err)
	}
	if _, err := normalizedEmail("not-an-email"); err == nil {
		t.Fatal("invalid email was accepted")
	}
}

func TestProfileNamesMustBePresentAndBounded(t *testing.T) {
	if !validName("Engjëll") || validName("   ") || validName(strings.Repeat("a", 101)) {
		t.Fatal("profile name validation accepted invalid input or rejected a valid name")
	}
}

func TestAddressValidationRequiresDeliveryDetails(t *testing.T) {
	valid := addressRequest{
		Label: "Shtëpia", Recipient: "Engjëll Mustafa", Phone: "+383 44 000 000",
		Street: "Rruga e Prishtinës 1", City: "Prishtinë", PostalCode: "10000", Note: "Telefononi para dorëzimit",
	}
	if !validAddress(valid) {
		t.Fatal("complete delivery address was rejected")
	}
	valid.Street = ""
	if validAddress(valid) {
		t.Fatal("address without a street was accepted")
	}
}

func TestValidPasswordChange(t *testing.T) {
	valid := passwordChangeRequest{
		CurrentPassword: "old-password",
		NewPassword:     "new-password-long",
		ConfirmPassword: "new-password-long",
	}
	if !validPasswordChange(valid) {
		t.Fatal("valid password change was rejected")
	}
	tests := []passwordChangeRequest{
		{NewPassword: "new-password-long", ConfirmPassword: "new-password-long"},
		{CurrentPassword: "old-password", NewPassword: "short", ConfirmPassword: "short"},
		{CurrentPassword: "old-password", NewPassword: "new-password-long", ConfirmPassword: "different-password"},
		{CurrentPassword: "same-password-long", NewPassword: "same-password-long", ConfirmPassword: "same-password-long"},
		{CurrentPassword: strings.Repeat("a", 129), NewPassword: "new-password-long", ConfirmPassword: "new-password-long"},
	}
	for _, test := range tests {
		if validPasswordChange(test) {
			t.Errorf("invalid password change was accepted: current length %d, new length %d", len(test.CurrentPassword), len(test.NewPassword))
		}
	}
}

func TestValidateIdentityConfig(t *testing.T) {
	tests := []struct {
		name            string
		publicURL       string
		secureCookie    bool
		exposeDevTokens bool
		wantErr         bool
	}{
		{name: "local HTTP defaults", publicURL: "http://localhost:3000"},
		{name: "HTTPS with secure cookie", publicURL: "https://shopclass.example", secureCookie: true},
		{name: "HTTPS with insecure cookie", publicURL: "https://shopclass.example", wantErr: true},
		{name: "HTTPS with development tokens", publicURL: "https://shopclass.example", secureCookie: true, exposeDevTokens: true, wantErr: true},
		{name: "relative URL", publicURL: "/shop", wantErr: true},
		{name: "unsupported scheme", publicURL: "ftp://shopclass.example", wantErr: true},
		{name: "URL with path", publicURL: "https://shopclass.example/store", secureCookie: true, wantErr: true},
		{name: "URL with query", publicURL: "https://shopclass.example?next=/account", secureCookie: true, wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateIdentityConfig(test.publicURL, test.secureCookie, test.exposeDevTokens)
			if (err != nil) != test.wantErr {
				t.Fatalf("validateIdentityConfig() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

func TestStoredTokenHashMatchesPresentedToken(t *testing.T) {
	token, stored, err := randomToken()
	if err != nil {
		t.Fatal(err)
	}
	presented := sha256.Sum256([]byte(token))
	if string(stored) != string(presented[:]) {
		t.Fatal("stored token hash cannot be verified from the presented token")
	}
}

func TestTOTPMatchesRFC6238Vector(t *testing.T) {
	// RFC 6238 SHA-1 test secret "12345678901234567890", T=59s -> 94287082 (8 digits); 6 digits -> 287082.
	secret := totpEncoding.EncodeToString([]byte("12345678901234567890"))
	code, err := totpCode(secret, 59/30)
	if err != nil || code != "287082" {
		t.Fatalf("totpCode = %s, %v", code, err)
	}
	now := time.Unix(59, 0)
	if step := verifyTOTP(secret, "287082", now, -1); step != 1 {
		t.Fatalf("verify step = %d", step)
	}
	if step := verifyTOTP(secret, "287082", now, 1); step != -1 {
		t.Fatal("replayed code accepted")
	}
	if step := verifyTOTP(secret, "000000", now, -1); step != -1 {
		t.Fatal("wrong code accepted")
	}
}

func TestMFASecretSealing(t *testing.T) {
	sealed, err := sealSecret("pepper", "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatal(err)
	}
	if opened, err := openSecret("pepper", sealed); err != nil || opened != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("opened = %q, %v", opened, err)
	}
	if _, err := openSecret("other-pepper", sealed); err == nil {
		t.Fatal("secret opened with the wrong key")
	}
}

func TestRoleGrantPolicy(t *testing.T) {
	cases := []struct {
		actor, role string
		want        bool
	}{
		{"ADMIN", "SUPPORT_AGENT", true}, {"ADMIN", "ADMIN", false}, {"SUPER_ADMIN", "ADMIN", true},
		{"SUPER_ADMIN", "SUPER_ADMIN", true}, {"CUSTOMER", "SUPPORT_AGENT", false}, {"SUPER_ADMIN", "SELLER_OWNER", false},
	}
	for _, c := range cases {
		if got := canGrant(c.actor, c.role); got != c.want {
			t.Errorf("canGrant(%s,%s) = %v, want %v", c.actor, c.role, got, c.want)
		}
	}
}

func TestLinkingAllowedOnlyForVerifiedEmailProviders(t *testing.T) {
	if !linkingAllowed("google") || !linkingAllowed("apple") || linkingAllowed("facebook") {
		t.Fatal("unexpected provider linking policy")
	}
}
