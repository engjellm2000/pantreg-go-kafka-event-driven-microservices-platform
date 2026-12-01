package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/shopclass/commerce/contracts"
)

func TestNewRaiAcceptProviderRequiresHTTPSCallbacks(t *testing.T) {
	if _, err := newRaiAcceptProvider("user", "password", "http://shop.test/return", "https://shop.test/callback"); err == nil {
		t.Fatal("provider accepted a non-HTTPS return URL")
	}
	if _, err := newRaiAcceptProvider("", "password", "https://shop.test/return", "https://shop.test/callback"); err == nil {
		t.Fatal("provider accepted missing credentials")
	}
	if _, err := newRaiAcceptProvider("user", "password", "https://shop.test/return", "https://shop.test/callback"); err != nil {
		t.Fatalf("provider rejected valid configuration: %v", err)
	}
}

func TestRaiAcceptHostedSessionUsesAuthenticatedTwoStepFlow(t *testing.T) {
	var orderRequest raiAcceptSessionPayload
	var checkoutRequest raiAcceptSessionPayload
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/api/login":
			if r.Method != http.MethodPost {
				t.Fatalf("login method = %s", r.Method)
			}
			var body struct {
				Username string `json:"username"`
				Password string `json:"password"`
				Context  struct {
					Type string `json:"type"`
				} `json:"integrationContext"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.Username != "merchant" || body.Password != "secret" || body.Context.Type != "CODE" {
				t.Fatalf("unexpected login request: %+v", body)
			}
			_, _ = w.Write([]byte(`{"accessToken":"access","accessTokenExpiresIn":3600,"refreshToken":"refresh","refreshTokenExpiresIn":7200}`))
		case "/orders":
			if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer access" {
				t.Fatalf("unexpected create-order request: %s %s", r.Method, r.Header.Get("Authorization"))
			}
			if err := json.NewDecoder(r.Body).Decode(&orderRequest); err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte(`{"orderIdentification":"bank-order-1"}`))
		case "/orders/bank-order-1/checkout":
			if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer access" {
				t.Fatalf("unexpected checkout request: %s %s", r.Method, r.Header.Get("Authorization"))
			}
			if err := json.NewDecoder(r.Body).Decode(&checkoutRequest); err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte(`{"sessionId":"session-1","paymentRedirectURL":"https://pay.raiaccept.com/session-1"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	provider, err := newRaiAcceptProvider("merchant", "secret", "https://shop.test/return", "https://shop.test/v1/provider-webhooks/raiaccept")
	if err != nil {
		t.Fatal(err)
	}
	provider.client = server.Client()
	provider.apiURL = server.URL
	provider.authURL = server.URL

	data := contracts.PaymentRequestedData{
		OrderID: "shop-order-1", PaymentMethod: "RAIFFEISEN", TotalMinor: 1250, Currency: "EUR",
		Contact:  contracts.ContactData{Name: "Arta Krasniqi", Email: "arta@example.test", Phone: "+38344123456"},
		Delivery: contracts.DeliveryAddressData{Address: "Rruga Test 1", City: "Prishtine", PostalCode: "10000"},
	}
	token, err := provider.accessToken(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	orderID, payload, err := provider.createOrder(context.Background(), data, token)
	if err != nil {
		t.Fatal(err)
	}
	session, err := provider.createPaymentSession(context.Background(), token, orderID, payload)
	if err != nil {
		t.Fatal(err)
	}
	if orderID != "bank-order-1" || session.SessionID != "session-1" || session.RedirectURL != "https://pay.raiaccept.com/session-1" {
		t.Fatalf("unexpected provider session: order=%q session=%+v", orderID, session)
	}
	if orderRequest.Invoice.MerchantOrderReference != data.OrderID ||
		orderRequest.Invoice.Amount != 12.5 || orderRequest.Invoice.Currency != "EUR" ||
		orderRequest.PaymentMethodPreference != "CARD" {
		t.Fatalf("unexpected bank order payload: %+v", orderRequest.Invoice)
	}
	if !reflect.DeepEqual(orderRequest, checkoutRequest) {
		t.Fatal("checkout request did not reuse the created order details")
	}
	if orderRequest.URLs["notificationUrl"] != "https://shop.test/v1/provider-webhooks/raiaccept" {
		t.Fatalf("unexpected notification URL: %+v", orderRequest.URLs)
	}
}

func TestRaiAcceptNotificationMustMatchAuthenticatedTransaction(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/api/login":
			_, _ = w.Write([]byte(`{"accessToken":"access","accessTokenExpiresIn":3600,"refreshToken":"refresh","refreshTokenExpiresIn":7200}`))
		case "/orders/bank-order-1/transactions/tx-1":
			if r.Header.Get("Authorization") != "Bearer access" {
				t.Fatalf("transaction lookup omitted bearer token")
			}
			_, _ = w.Write([]byte(`{"order":{"orderIdentification":"bank-order-1","invoice":{"amount":12.5,"currency":"EUR","merchantOrderReference":"shop-order-1"}},"transaction":{"transactionId":"tx-1","transactionAmount":12.5,"transactionCurrency":"EUR","transactionType":"PURCHASE","status":"PAID"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	provider, err := newRaiAcceptProvider("merchant", "secret", "https://shop.test/return", "https://shop.test/notify")
	if err != nil {
		t.Fatal(err)
	}
	provider.client = server.Client()
	provider.apiURL = server.URL
	provider.authURL = server.URL

	details, err := provider.verifyTransaction(context.Background(), "bank-order-1", "tx-1")
	if err != nil {
		t.Fatal(err)
	}
	if details.Order.Invoice.MerchantOrderReference != "shop-order-1" ||
		details.Transaction.Status != "PAID" ||
		!raiAcceptAmountMatches(details.Transaction.TransactionAmount, 1250) {
		t.Fatalf("unexpected verified transaction: %+v", details)
	}
	if raiAcceptAmountMatches(12.49, 1250) || raiAcceptAmountMatches(12.5, 1249) {
		t.Fatal("accepted a mismatched bank transaction amount")
	}
}

func TestRaiAcceptPayloadRejectsUnsupportedAmounts(t *testing.T) {
	provider, err := newRaiAcceptProvider("merchant", "secret", "https://shop.test/return", "https://shop.test/notify")
	if err != nil {
		t.Fatal(err)
	}
	_, err = provider.createOrderPayload(contracts.PaymentRequestedData{
		OrderID: "order-1", TotalMinor: 1000, Currency: "USD",
		Contact:  contracts.ContactData{Name: "Test User", Email: "test@example.test", Phone: "+38344123456"},
		Delivery: contracts.DeliveryAddressData{Address: "Street", City: "Prishtine"},
	})
	if err == nil {
		t.Fatal("accepted an unsupported currency")
	}
}

func TestRaiAcceptRefundUsesPurchaseTransactionAndEURAmount(t *testing.T) {
	var refundRequest map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/api/login":
			_, _ = w.Write([]byte(`{"accessToken":"access","accessTokenExpiresIn":3600,"refreshToken":"refresh","refreshTokenExpiresIn":7200}`))
		case "/orders/bank-order-1/transactions/tx-purchase/refund":
			if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer access" {
				t.Fatalf("unexpected refund request: %s %s", r.Method, r.Header.Get("Authorization"))
			}
			if err := json.NewDecoder(r.Body).Decode(&refundRequest); err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte(`{"transactionId":"tx-refund-1"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	provider, err := newRaiAcceptProvider("merchant", "secret", "https://shop.test/return", "https://shop.test/notify")
	if err != nil {
		t.Fatal(err)
	}
	provider.client = server.Client()
	provider.apiURL = server.URL
	provider.authURL = server.URL
	token, err := provider.accessToken(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	refundID, err := provider.refund(context.Background(), token, "bank-order-1", "tx-purchase", 1250, "EUR")
	if err != nil {
		t.Fatal(err)
	}
	if refundID != "tx-refund-1" {
		t.Fatalf("refundID = %q; want tx-refund-1", refundID)
	}
	if refundRequest["amount"] != 12.5 || refundRequest["currency"] != "EUR" {
		t.Fatalf("unexpected refund request: %+v", refundRequest)
	}
}
