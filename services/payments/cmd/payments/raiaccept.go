package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/shopclass/commerce/contracts"
)

const (
	raiAcceptAPIURL  = "https://trapi.raiaccept.com"
	raiAcceptAuthURL = "https://auth.raiaccept.com"
)

type raiAcceptProvider struct {
	username        string
	password        string
	returnURL       string
	notificationURL string
	client          *http.Client
	apiURL          string
	authURL         string

	mu                 sync.Mutex
	accessTokenValue   string
	accessTokenExpiry  time.Time
	refreshToken       string
	refreshTokenExpiry time.Time
}

type raiAcceptSession struct {
	OrderIdentification string `json:"orderIdentification"`
	SessionID           string `json:"sessionId"`
	RedirectURL         string `json:"paymentRedirectURL"`
}

type raiAcceptTransaction struct {
	TransactionID       string  `json:"transactionId"`
	TransactionAmount   float64 `json:"transactionAmount"`
	TransactionCurrency string  `json:"transactionCurrency"`
	TransactionType     string  `json:"transactionType"`
	Status              string  `json:"status"`
}

type raiAcceptOrder struct {
	OrderIdentification string `json:"orderIdentification"`
	Invoice             struct {
		Amount                 float64 `json:"amount"`
		Currency               string  `json:"currency"`
		MerchantOrderReference string  `json:"merchantOrderReference"`
	} `json:"invoice"`
}

type raiAcceptTransactionDetails struct {
	Order       raiAcceptOrder       `json:"order"`
	Transaction raiAcceptTransaction `json:"transaction"`
}

type raiAcceptRefundResponse struct {
	TransactionID string `json:"transactionId"`
}

type raiAcceptSessionPayload struct {
	Consumer                map[string]string `json:"consumer"`
	BillingAddress          map[string]string `json:"billingAddress"`
	ShippingAddress         map[string]string `json:"shippingAddress"`
	Invoice                 raiAcceptInvoice  `json:"invoice"`
	URLs                    map[string]string `json:"urls"`
	PaymentMethodPreference string            `json:"paymentMethodPreference"`
	LinkID                  string            `json:"linkId"`
}

type raiAcceptInvoice struct {
	Amount                 float64                `json:"amount"`
	Currency               string                 `json:"currency"`
	Description            string                 `json:"description"`
	Items                  []raiAcceptInvoiceItem `json:"items"`
	MerchantOrderReference string                 `json:"merchantOrderReference"`
}

type raiAcceptInvoiceItem struct {
	Description   string  `json:"description"`
	NumberOfItems int     `json:"numberOfItems"`
	Price         float64 `json:"price"`
}

type raiAcceptAPIError struct {
	status    int
	ambiguous bool
}

func (e *raiAcceptAPIError) Error() string {
	return fmt.Sprintf("RaiAccept API request failed with status %d", e.status)
}

func newRaiAcceptProvider(username, password, returnURL, notificationURL string) (*raiAcceptProvider, error) {
	if username == "" || password == "" || !validHTTPSURL(returnURL) || !validHTTPSURL(notificationURL) {
		return nil, errors.New("RaiAccept credentials and HTTPS return/notification URLs are required")
	}
	return &raiAcceptProvider{
		username:        username,
		password:        password,
		returnURL:       returnURL,
		notificationURL: notificationURL,
		client:          &http.Client{Timeout: 15 * time.Second},
		apiURL:          raiAcceptAPIURL,
		authURL:         raiAcceptAuthURL,
	}, nil
}

func validHTTPSURL(value string) bool {
	parsed, err := url.ParseRequestURI(value)
	return err == nil && parsed.Scheme == "https" && parsed.Host != ""
}

func (p *raiAcceptProvider) ready() bool {
	return p != nil
}

func raiAcceptFromEnv() (*raiAcceptProvider, error) {
	username := os.Getenv("RAIACCEPT_USERNAME")
	password := os.Getenv("RAIACCEPT_PASSWORD")
	returnURL := os.Getenv("RAIACCEPT_RETURN_URL")
	notificationURL := os.Getenv("RAIACCEPT_NOTIFICATION_URL")
	if username == "" && password == "" && returnURL == "" && notificationURL == "" {
		return nil, nil
	}
	return newRaiAcceptProvider(username, password, returnURL, notificationURL)
}

func (p *raiAcceptProvider) accessToken(ctx context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := time.Now()
	if p.accessTokenValue != "" && now.Add(time.Minute).Before(p.accessTokenExpiry) {
		return p.accessTokenValue, nil
	}
	integrationContext := map[string]any{
		"type": "CODE",
		"data": map[string]string{
			"name":    "ShopClass",
			"version": "1.0.0",
			"vendor":  "ShopClass",
		},
	}
	if p.refreshToken != "" && now.Before(p.refreshTokenExpiry) {
		var refreshed struct {
			AccessToken          string `json:"accessToken"`
			AccessTokenExpiresIn int    `json:"accessTokenExpiresIn"`
		}
		err := p.doJSON(ctx, http.MethodPost, p.authURL+"/auth/api/refresh", "", map[string]any{
			"refreshToken":       p.refreshToken,
			"integrationContext": integrationContext,
		}, &refreshed)
		if err == nil && refreshed.AccessToken != "" && refreshed.AccessTokenExpiresIn > 0 {
			p.accessTokenValue = refreshed.AccessToken
			p.accessTokenExpiry = now.Add(time.Duration(refreshed.AccessTokenExpiresIn) * time.Second)
			return p.accessTokenValue, nil
		}
		p.accessTokenValue = ""
		p.refreshToken = ""
	}

	var tokens struct {
		AccessToken           string `json:"accessToken"`
		AccessTokenExpiresIn  int    `json:"accessTokenExpiresIn"`
		RefreshToken          string `json:"refreshToken"`
		RefreshTokenExpiresIn int    `json:"refreshTokenExpiresIn"`
	}
	if err := p.doJSON(ctx, http.MethodPost, p.authURL+"/auth/api/login", "", map[string]any{
		"username":           p.username,
		"password":           p.password,
		"integrationContext": integrationContext,
	}, &tokens); err != nil {
		return "", err
	}
	if tokens.AccessToken == "" || tokens.AccessTokenExpiresIn < 1 {
		return "", errors.New("RaiAccept authentication response is incomplete")
	}
	p.accessTokenValue = tokens.AccessToken
	p.accessTokenExpiry = now.Add(time.Duration(tokens.AccessTokenExpiresIn) * time.Second)
	p.refreshToken = tokens.RefreshToken
	p.refreshTokenExpiry = now.Add(time.Duration(tokens.RefreshTokenExpiresIn) * time.Second)
	return p.accessTokenValue, nil
}

func (p *raiAcceptProvider) createOrder(ctx context.Context, data contracts.PaymentRequestedData, token string) (string, raiAcceptSessionPayload, error) {
	payload, err := p.createOrderPayload(data)
	if err != nil {
		return "", raiAcceptSessionPayload{}, err
	}
	var orderResponse struct {
		OrderIdentification string `json:"orderIdentification"`
	}
	if err := p.doJSON(ctx, http.MethodPost, p.apiURL+"/orders", token, payload, &orderResponse); err != nil {
		return "", raiAcceptSessionPayload{}, err
	}
	if orderResponse.OrderIdentification == "" {
		return "", raiAcceptSessionPayload{}, errors.New("RaiAccept order response is missing its identifier")
	}
	return orderResponse.OrderIdentification, payload, nil
}

func (p *raiAcceptProvider) createOrderPayload(data contracts.PaymentRequestedData) (raiAcceptSessionPayload, error) {
	if data.TotalMinor <= 0 || !strings.EqualFold(data.Currency, "EUR") {
		return raiAcceptSessionPayload{}, errors.New("RaiAccept checkout currently requires a positive EUR total")
	}
	if data.Contact.Name == "" || data.Contact.Email == "" || data.Contact.Phone == "" ||
		data.Delivery.Address == "" || data.Delivery.City == "" {
		return raiAcceptSessionPayload{}, errors.New("RaiAccept checkout requires complete customer and delivery details")
	}

	firstName, lastName := splitName(data.Contact.Name)
	amount := float64(data.TotalMinor) / 100
	payload := raiAcceptSessionPayload{
		Consumer: map[string]string{
			"firstName": firstName,
			"lastName":  lastName,
			"email":     strings.TrimSpace(data.Contact.Email),
			"phone":     strings.TrimSpace(data.Contact.Phone),
		},
		BillingAddress: map[string]string{
			"firstName": firstName, "lastName": lastName, "addressStreet1": strings.TrimSpace(data.Delivery.Address),
			"city": strings.TrimSpace(data.Delivery.City), "postalCode": strings.TrimSpace(data.Delivery.PostalCode), "country": "XKX",
		},
		ShippingAddress: map[string]string{
			"firstName": firstName, "lastName": lastName, "addressStreet1": strings.TrimSpace(data.Delivery.Address),
			"city": strings.TrimSpace(data.Delivery.City), "postalCode": strings.TrimSpace(data.Delivery.PostalCode), "country": "XKX",
		},
		Invoice: raiAcceptInvoice{
			Amount: amount, Currency: strings.ToUpper(data.Currency), Description: "ShopClass order " + data.OrderID,
			Items:                  []raiAcceptInvoiceItem{{Description: "ShopClass order", NumberOfItems: 1, Price: amount}},
			MerchantOrderReference: data.OrderID,
		},
		URLs: map[string]string{
			"cancelUrl": p.returnURL, "failUrl": p.returnURL, "successUrl": p.returnURL,
			"notificationUrl": p.notificationURL,
		},
		PaymentMethodPreference: "CARD",
	}
	return payload, nil
}

func (p *raiAcceptProvider) createPaymentSession(ctx context.Context, token, orderIdentification string, payload raiAcceptSessionPayload) (raiAcceptSession, error) {
	var session raiAcceptSession
	endpoint := p.apiURL + "/orders/" + url.PathEscape(orderIdentification) + "/checkout"
	if err := p.doJSON(ctx, http.MethodPost, endpoint, token, payload, &session); err != nil {
		return raiAcceptSession{}, err
	}
	session.OrderIdentification = orderIdentification
	if !validHTTPSURL(session.RedirectURL) || session.SessionID == "" {
		return raiAcceptSession{}, errors.New("RaiAccept checkout response is incomplete")
	}
	return session, nil
}

func (p *raiAcceptProvider) verifyTransaction(ctx context.Context, orderIdentification, transactionID string) (raiAcceptTransactionDetails, error) {
	token, err := p.accessToken(ctx)
	if err != nil {
		return raiAcceptTransactionDetails{}, err
	}
	endpoint := p.apiURL + "/orders/" + url.PathEscape(orderIdentification) + "/transactions/" + url.PathEscape(transactionID)
	var details raiAcceptTransactionDetails
	if err := p.doJSON(ctx, http.MethodGet, endpoint, token, nil, &details); err != nil {
		return raiAcceptTransactionDetails{}, err
	}
	if details.Transaction.TransactionID != transactionID ||
		details.Order.OrderIdentification != orderIdentification {
		return raiAcceptTransactionDetails{}, errors.New("RaiAccept transaction response does not match the notification")
	}
	return details, nil
}

func (p *raiAcceptProvider) refund(ctx context.Context, token, orderIdentification, purchaseTransactionID string, amountMinor int64, currency string) (string, error) {
	if amountMinor <= 0 || !strings.EqualFold(currency, "EUR") {
		return "", errors.New("RaiAccept refunds require a positive EUR amount")
	}
	payload := map[string]any{
		"amount":   float64(amountMinor) / 100,
		"currency": "EUR",
	}
	var response raiAcceptRefundResponse
	endpoint := p.apiURL + "/orders/" + url.PathEscape(orderIdentification) +
		"/transactions/" + url.PathEscape(purchaseTransactionID) + "/refund"
	if err := p.doJSON(ctx, http.MethodPost, endpoint, token, payload, &response); err != nil {
		return "", err
	}
	if response.TransactionID == "" {
		return "", errors.New("RaiAccept refund response is missing its transaction identifier")
	}
	return response.TransactionID, nil
}

func (p *raiAcceptProvider) doJSON(ctx context.Context, method, endpoint, token string, input, output any) error {
	var body io.Reader
	if input != nil {
		encoded, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	request.Header.Set("Accept", "application/json")
	if input != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := p.client.Do(request)
	if err != nil {
		return &raiAcceptAPIError{ambiguous: method != http.MethodGet}
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return &raiAcceptAPIError{status: response.StatusCode, ambiguous: method != http.MethodGet && response.StatusCode >= 500}
	}
	if output == nil {
		return nil
	}
	if err := json.Unmarshal(responseBody, output); err != nil {
		return err
	}
	return nil
}

func splitName(name string) (string, string) {
	parts := strings.Fields(strings.TrimSpace(name))
	if len(parts) == 0 {
		return "", ""
	}
	if len(parts) == 1 {
		return parts[0], parts[0]
	}
	return parts[0], strings.Join(parts[1:], " ")
}

func raiAcceptAmountMatches(amount float64, amountMinor int64) bool {
	return amount >= 0 && int64(amount*100+0.5) == amountMinor
}
