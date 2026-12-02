package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/eventbus"
	"github.com/shopclass/commerce/platform/ids"
	"github.com/shopclass/commerce/platform/ordertracking"
)

// Invoicing rules:
//   - One invoice per order and seller of record ("issuer"). ShopClass issues
//     for its own lines; each marketplace seller issues for theirs, including
//     the delivery fee charged for that seller's shipment.
//   - Prices are VAT-inclusive. Each line shows its VAT rate and amount; the
//     platform-funded coupon discount reduces the line it was allocated to.
//   - Numbers are gap-free per issuer, series (INV / CN) and year: allocated
//     inside the issuing transaction, so a rollback never burns a number.
//   - Refunds produce credit notes that reference the corrected invoice.
//   - Fiscalization: documents are marked NOT_FISCALIZED until a certified
//     fiscal adapter is connected (see fiscalize).

const platformIssuer = "shopclass"

type issuer struct {
	ID, Name, LegalName, TaxNumber, Address string
}

func platformIssuerDetails() issuer {
	return issuer{
		ID:        platformIssuer,
		Name:      "ShopClass",
		LegalName: envOr("INVOICE_PLATFORM_LEGAL_NAME", "ShopClass"),
		TaxNumber: os.Getenv("INVOICE_PLATFORM_TAX_NUMBER"),
		Address:   os.Getenv("INVOICE_PLATFORM_ADDRESS"),
	}
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func lookupIssuer(ctx context.Context, tx pgx.Tx, sellerID, fallbackName string) (issuer, error) {
	if sellerID == "" || sellerID == platformIssuer {
		return platformIssuerDetails(), nil
	}
	found := issuer{ID: sellerID, Name: fallbackName, LegalName: fallbackName}
	err := tx.QueryRow(ctx, `SELECT store_name,legal_name,tax_number,business_address FROM seller_profiles WHERE seller_id=$1`, sellerID).
		Scan(&found.Name, &found.LegalName, &found.TaxNumber, &found.Address)
	if errors.Is(err, pgx.ErrNoRows) {
		return found, nil
	}
	if found.LegalName == "" {
		found.LegalName = found.Name
	}
	return found, err
}

// vatOf extracts the VAT contained in a VAT-inclusive amount, rounded half-up.
func vatOf(grossMinor, rateBps int64) int64 {
	if grossMinor <= 0 || rateBps <= 0 {
		return 0
	}
	return (grossMinor*rateBps*2 + (10000 + rateBps)) / (2 * (10000 + rateBps))
}

type draftLine struct {
	ProductID, Description         string
	Quantity                       int
	UnitMinor, DiscountMinor       int64
	VATRateBps, VATMinor, NetMinor int64
}

type draftInvoice struct {
	Issuer issuer
	Lines  []draftLine
}

// buildDrafts groups an order into one draft per issuer.
func buildDrafts(order contracts.OrderPlacedData) map[string]*draftInvoice {
	drafts := map[string]*draftInvoice{}
	get := func(merchantID, merchantName string) *draftInvoice {
		if merchantID == "" {
			merchantID = platformIssuer
		}
		draft, ok := drafts[merchantID]
		if !ok {
			draft = &draftInvoice{Issuer: issuer{ID: merchantID, Name: merchantName}}
			drafts[merchantID] = draft
		}
		return draft
	}
	for _, line := range orderLines(order) {
		rate, vat := line.VATRateBps, line.VATMinor
		net := line.UnitPriceMinor*int64(line.Quantity) - line.DiscountMinor
		if rate == 0 && vat == 0 {
			// Orders from before VAT tracking: standard rate.
			rate = 1800
			vat = vatOf(net, rate)
		}
		description := line.Name
		if description == "" {
			description = line.ProductID
		}
		draft := get(line.MerchantID, line.MerchantName)
		draft.Lines = append(draft.Lines, draftLine{ProductID: line.ProductID, Description: description, Quantity: line.Quantity,
			UnitMinor: line.UnitPriceMinor, DiscountMinor: line.DiscountMinor, VATRateBps: rate, VATMinor: vat, NetMinor: net})
	}
	if order.Breakdown != nil {
		for _, shipping := range order.Breakdown.Shipping {
			if shipping.FeeMinor <= 0 {
				continue
			}
			draft := get(shipping.MerchantID, "")
			draft.Lines = append(draft.Lines, draftLine{ProductID: "SHIPPING", Description: "Dergesa / Delivery", Quantity: 1,
				UnitMinor: shipping.FeeMinor, VATRateBps: 1800, VATMinor: shipping.VATMinor, NetMinor: shipping.FeeMinor})
		}
	}
	return drafts
}

func (d draftInvoice) totals() (total, vat int64) {
	for _, line := range d.Lines {
		total += line.NetMinor
		vat += line.VATMinor
	}
	return total, vat
}

// createDrafts stores one DRAFT invoice per issuer for a placed order.
func createDrafts(ctx context.Context, tx pgx.Tx, order contracts.OrderPlacedData) error {
	drafts := buildDrafts(order)
	issuerIDs := make([]string, 0, len(drafts))
	for id := range drafts {
		issuerIDs = append(issuerIDs, id)
	}
	sort.Strings(issuerIDs)
	buyerAddress := strings.TrimSpace(strings.Join([]string{order.Delivery.Address, order.Delivery.PostalCode, order.Delivery.City}, ", "))
	for _, issuerID := range issuerIDs {
		draft := drafts[issuerID]
		details, err := lookupIssuer(ctx, tx, issuerID, draft.Issuer.Name)
		if err != nil {
			return err
		}
		total, vat := draft.totals()
		invoiceID := ids.New()
		tag, err := tx.Exec(ctx, `INSERT INTO invoices(id,order_id,customer_id,status,total_minor,currency,contact_email,document_type,
			issuer_id,issuer_name,issuer_legal_name,issuer_tax_number,issuer_address,buyer_name,buyer_address,vat_minor)
			VALUES($1,$2,$3,'DRAFT',$4,$5,$6,'INVOICE',$7,$8,$9,$10,$11,$12,$13,$14)
			ON CONFLICT (order_id, issuer_id) WHERE document_type='INVOICE' DO NOTHING`,
			invoiceID, order.OrderID, order.CustomerID, total, strings.ToUpper(order.Currency), order.Contact.Email,
			issuerID, details.Name, details.LegalName, details.TaxNumber, details.Address, order.Contact.Name, buyerAddress, vat)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		for _, line := range draft.Lines {
			if _, err := tx.Exec(ctx, `INSERT INTO invoice_lines(invoice_id,product_id,quantity,unit_price_minor,description,
				vat_rate_bps,vat_minor,discount_minor,line_total_minor) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
				ON CONFLICT DO NOTHING`, invoiceID, line.ProductID, line.Quantity, line.UnitMinor, line.Description,
				line.VATRateBps, line.VATMinor, line.DiscountMinor, line.NetMinor); err != nil {
				return err
			}
		}
	}
	return nil
}

// nextNumber allocates the next gap-free number for an issuer/series/year.
func nextNumber(ctx context.Context, tx pgx.Tx, issuerID, series string, year int) (int64, error) {
	var number int64
	err := tx.QueryRow(ctx, `INSERT INTO invoice_sequences(issuer_id,series,year,last_number) VALUES($1,$2,$3,1)
		ON CONFLICT(issuer_id,series,year) DO UPDATE SET last_number=invoice_sequences.last_number+1
		RETURNING last_number`, issuerID, series, year).Scan(&number)
	return number, err
}

// formatNumber renders e.g. SC-2026-000042 (platform), SC-1A2B3C4D-2026-000007
// (seller) and SC-CN-2026-000003 (platform credit note).
func formatNumber(issuerID, series string, year int, number int64) string {
	prefix := "SC"
	if issuerID != platformIssuer {
		short := strings.ToUpper(issuerID)
		if len(short) > 8 {
			short = short[:8]
		}
		prefix += "-" + short
	}
	if series == "CN" {
		prefix += "-CN"
	}
	return fmt.Sprintf("%s-%d-%06d", prefix, year, number)
}

// fiscalize is the boundary for a certified fiscal adapter. None is connected,
// so documents are recorded as NOT_FISCALIZED and say so on the PDF.
func fiscalize(context.Context, document) string { return "NOT_FISCALIZED" }

func loadDocument(ctx context.Context, tx pgx.Tx, invoiceID string) (document, error) {
	var doc document
	err := tx.QueryRow(ctx, `SELECT id,order_id,customer_id,document_type,total_minor,vat_minor,currency,COALESCE(contact_email,''),
		issuer_id,issuer_name,issuer_legal_name,issuer_tax_number,issuer_address,buyer_name,buyer_address,
		COALESCE(related_invoice_id,''),COALESCE(invoice_number,'')
		FROM invoices WHERE id=$1 FOR UPDATE`, invoiceID).Scan(&doc.ID, &doc.OrderID, &doc.CustomerID, &doc.Type, &doc.TotalMinor,
		&doc.VATMinor, &doc.Currency, &doc.Recipient, &doc.Issuer.ID, &doc.Issuer.Name, &doc.Issuer.LegalName,
		&doc.Issuer.TaxNumber, &doc.Issuer.Address, &doc.BuyerName, &doc.BuyerAddress, &doc.RelatedInvoiceID, &doc.Number)
	if err != nil {
		return doc, err
	}
	rows, err := tx.Query(ctx, `SELECT product_id,description,quantity,unit_price_minor,discount_minor,vat_rate_bps,vat_minor,line_total_minor
		FROM invoice_lines WHERE invoice_id=$1 ORDER BY CASE WHEN product_id='SHIPPING' THEN 1 ELSE 0 END, product_id`, invoiceID)
	if err != nil {
		return doc, err
	}
	defer rows.Close()
	for rows.Next() {
		var line draftLine
		if err := rows.Scan(&line.ProductID, &line.Description, &line.Quantity, &line.UnitMinor, &line.DiscountMinor,
			&line.VATRateBps, &line.VATMinor, &line.NetMinor); err != nil {
			return doc, err
		}
		doc.Lines = append(doc.Lines, line)
	}
	return doc, rows.Err()
}

// issueDocument numbers, renders and publishes one DRAFT document.
func issueDocument(ctx context.Context, tx pgx.Tx, invoiceID, correlationID string, issuedAt time.Time) (document, error) {
	doc, err := loadDocument(ctx, tx, invoiceID)
	if err != nil {
		return doc, err
	}
	series := "INV"
	if doc.Type == "CREDIT_NOTE" {
		series = "CN"
		if doc.RelatedInvoiceID != "" {
			_ = tx.QueryRow(ctx, `SELECT COALESCE(invoice_number,'') FROM invoices WHERE id=$1`, doc.RelatedInvoiceID).Scan(&doc.RelatedNumber)
		}
	}
	number, err := nextNumber(ctx, tx, doc.Issuer.ID, series, issuedAt.Year())
	if err != nil {
		return doc, err
	}
	doc.Number = formatNumber(doc.Issuer.ID, series, issuedAt.Year(), number)
	doc.IssuedAt = issuedAt
	doc.FiscalStatus = fiscalize(ctx, doc)
	pdf := renderDocumentPDF(doc)
	digest := sha256.Sum256(pdf)
	if _, err := tx.Exec(ctx, `UPDATE invoices SET status='ISSUED',invoice_number=$2,issued_at=$3,pdf_content=$4,pdf_sha256=$5,
		fiscal_status=$6,updated_at=now() WHERE id=$1 AND status='DRAFT'`,
		doc.ID, doc.Number, issuedAt, pdf, hex.EncodeToString(digest[:]), doc.FiscalStatus); err != nil {
		return doc, err
	}
	event := contracts.NewEvent(ctx, contracts.InvoiceIssued, "invoicing", "invoice", doc.ID, correlationID, "",
		contracts.InvoiceIssuedData{InvoiceID: doc.ID, InvoiceNumber: doc.Number, OrderID: doc.OrderID,
			CustomerID: doc.CustomerID, Recipient: doc.Recipient}, issuedAt)
	return doc, queue(ctx, tx, "commerce.invoicing.v1", event.ID, event.Key, event, event.OccurredAt)
}

// issueDraftsForOrder issues every draft of a paid order and emails the
// customer once with all document numbers.
func issueDraftsForOrder(ctx context.Context, tx pgx.Tx, orderID, correlationID string) error {
	var paymentID string
	if err := tx.QueryRow(ctx, "SELECT payment_id FROM captured_payments WHERE order_id=$1", orderID).Scan(&paymentID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	rows, err := tx.Query(ctx, `SELECT id FROM invoices WHERE order_id=$1 AND status='DRAFT' AND document_type='INVOICE'
		ORDER BY issuer_id`, orderID)
	if err != nil {
		return err
	}
	draftIDs := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		draftIDs = append(draftIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	issuedAt := time.Now().UTC()
	numbers, recipient, customerID := []string{}, "", ""
	for _, id := range draftIDs {
		doc, err := issueDocument(ctx, tx, id, correlationID, issuedAt)
		if err != nil {
			return err
		}
		numbers = append(numbers, doc.Number)
		recipient, customerID = doc.Recipient, doc.CustomerID
	}
	if len(numbers) == 0 || recipient == "" {
		return nil
	}
	list := strings.Join(numbers, ", ")
	return queueEmail(ctx, tx, recipient, correlationID, orderID, "Fatura jote nga ShopClass "+list,
		documentsURL(orderID, customerID, time.Now()),
		"Faturat e porosise sate jane gati: "+list+". Hyr ne llogari per t'i shkarkuar: ",
		"Faturat e porosisë sate janë gati: "+list+". Shkarkoji këtu: ")
}

// documentsURL is where an invoice email sends a guest: a signed link that
// downloads the order's documents (see platform/ordertracking). It is "" for
// customers with an account, and when links are not configured; they are
// sent to their account.
func documentsURL(orderID, customerID string, now time.Time) string {
	secret := ordertracking.Secret()
	publicURL := strings.TrimRight(os.Getenv("APP_PUBLIC_URL"), "/")
	if secret == "" || publicURL == "" || !strings.HasPrefix(customerID, "guest-") {
		return ""
	}
	return publicURL + "/orders/track?t=" + url.QueryEscape(ordertracking.SignDocuments(secret, orderID, now.Add(ordertracking.Lifetime)))
}

// queueEmail sends accountText followed by the account URL, or, when the
// customer is a guest with a documents link, guestText followed by the link.
func queueEmail(ctx context.Context, tx pgx.Tx, recipient, correlationID, key, subject, guestLink, accountText, guestText string) error {
	publicURL := strings.TrimRight(os.Getenv("APP_PUBLIC_URL"), "/")
	if publicURL == "" {
		return errors.New("APP_PUBLIC_URL is required to send invoice email")
	}
	body := accountText + publicURL + "/account"
	if guestLink != "" {
		body = guestText + guestLink
	}
	email := contracts.NewEvent(ctx, contracts.EmailRequested, "invoicing", "invoice", key, correlationID, "",
		contracts.EmailRequestedData{Recipient: recipient, Subject: subject, Body: body}, time.Now().UTC())
	return queue(ctx, tx, "commerce.notifications.v1", email.ID, email.Key, email, email.OccurredAt)
}

// creditForRefund issues credit notes for a refund, allocating the refunded
// amount across the order's issued invoices in proportion to their totals.
func creditForRefund(ctx context.Context, tx pgx.Tx, data contracts.PaymentRefundedData, correlationID string) error {
	rows, err := tx.Query(ctx, `SELECT i.id,i.total_minor,i.vat_minor,
		COALESCE((SELECT sum(c.total_minor) FROM invoices c WHERE c.related_invoice_id=i.id AND c.document_type='CREDIT_NOTE'),0)
		FROM invoices i WHERE i.order_id=$1 AND i.document_type='INVOICE' AND i.status='ISSUED' ORDER BY i.issuer_id FOR UPDATE`, data.OrderID)
	if err != nil {
		return err
	}
	type issued struct {
		id                     string
		total, vat, alreadyCrd int64
	}
	invoices := []issued{}
	var grand int64
	for rows.Next() {
		var item issued
		if err := rows.Scan(&item.id, &item.total, &item.vat, &item.alreadyCrd); err != nil {
			rows.Close()
			return err
		}
		invoices = append(invoices, item)
		grand += item.total
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(invoices) == 0 {
		return eventbus.Permanentf("no issued invoice for refunded order %s", data.OrderID)
	}
	allocations := allocateCredit(data.AmountMinor, data.RemainingMinor <= 0, func() []creditable {
		out := make([]creditable, len(invoices))
		for i, item := range invoices {
			out[i] = creditable{total: item.total, credited: item.alreadyCrd}
		}
		return out
	}(), grand)
	issuedAt := time.Now().UTC()
	for i, amount := range allocations {
		if amount <= 0 {
			continue
		}
		source, err := loadDocument(ctx, tx, invoices[i].id)
		if err != nil {
			return err
		}
		vat := int64(0)
		if invoices[i].total > 0 {
			vat = invoices[i].vat * amount / invoices[i].total
		}
		creditID := ids.New()
		tag, err := tx.Exec(ctx, `INSERT INTO invoices(id,order_id,customer_id,status,total_minor,currency,contact_email,document_type,
			issuer_id,issuer_name,issuer_legal_name,issuer_tax_number,issuer_address,buyer_name,buyer_address,vat_minor,
			related_invoice_id,source_reference)
			VALUES($1,$2,$3,'DRAFT',$4,$5,$6,'CREDIT_NOTE',$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
			ON CONFLICT (related_invoice_id, source_reference) WHERE document_type='CREDIT_NOTE' DO NOTHING`,
			creditID, source.OrderID, source.CustomerID, amount, source.Currency, source.Recipient, source.Issuer.ID,
			source.Issuer.Name, source.Issuer.LegalName, source.Issuer.TaxNumber, source.Issuer.Address, source.BuyerName,
			source.BuyerAddress, vat, source.ID, data.RefundReference)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO invoice_lines(invoice_id,product_id,quantity,unit_price_minor,description,
			vat_rate_bps,vat_minor,discount_minor,line_total_minor) VALUES($1,'REFUND',1,$2,$3,0,$4,0,$2)`,
			creditID, amount, "Kthim per faturen / Refund of invoice "+source.Number, vat); err != nil {
			return err
		}
		doc, err := issueDocument(ctx, tx, creditID, correlationID, issuedAt)
		if err != nil {
			return err
		}
		if doc.Recipient != "" {
			if err := queueEmail(ctx, tx, doc.Recipient, correlationID, creditID, "Nota e kreditit "+doc.Number,
				documentsURL(doc.OrderID, doc.CustomerID, time.Now()),
				"Rimbursimi yt u regjistrua me noten e kreditit "+doc.Number+". Dokumenti eshte ne llogarine tende: ",
				"Rimbursimi yt u regjistrua me notën e kreditit "+doc.Number+". Shkarkoje këtu: "); err != nil {
				return err
			}
		}
	}
	return nil
}

type creditable struct{ total, credited int64 }

// allocateCredit splits a refund across invoices proportionally (full refunds
// credit whatever remains on each invoice). The last invoice absorbs rounding
// and no invoice is credited beyond its total.
func allocateCredit(amount int64, full bool, invoices []creditable, grand int64) []int64 {
	out := make([]int64, len(invoices))
	remaining := amount
	for i, item := range invoices {
		open := item.total - item.credited
		if open <= 0 {
			continue
		}
		share := open
		if !full {
			if grand > 0 {
				share = amount * item.total / grand
			}
			if i == len(invoices)-1 {
				share = remaining
			}
		}
		if share > open {
			share = open
		}
		if share < 0 {
			share = 0
		}
		out[i] = share
		remaining -= share
	}
	return out
}

func queue(ctx context.Context, tx pgx.Tx, topic, id, key string, event any, occurredAt time.Time) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO outbox(id,topic,event_key,payload,occurred_at) VALUES($1,$2,$3,$4,$5)", id, topic, key, payload, occurredAt)
	return err
}

func consumeOrderPaid(ctx context.Context, a *app, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.orders.v1", "invoicing-order-paid-v1", func(ctx context.Context, raw []byte) error {
		var envelope contracts.Event[json.RawMessage]
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return err
		}
		switch envelope.Type {
		case contracts.OrderPaid:
			var event contracts.Event[contracts.OrderPaidData]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			if event.Data.OrderID == "" || event.Data.PaymentID == "" || event.Data.ProviderReference == "" {
				return eventbus.Permanent(errors.New("invalid payment capture for invoice"))
			}
			return a.inTx(ctx, event.ID, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, "INSERT INTO captured_payments(order_id,payment_id,provider_reference) VALUES($1,$2,$3) ON CONFLICT(order_id) DO NOTHING",
					event.Data.OrderID, event.Data.PaymentID, event.Data.ProviderReference); err != nil {
					return err
				}
				return issueDraftsForOrder(ctx, tx, event.Data.OrderID, event.CorrelationID)
			})
		case contracts.OrderCancelled, contracts.OrderFailed:
			var event contracts.Event[struct {
				OrderID string `json:"orderId"`
			}]
			if err := json.Unmarshal(raw, &event); err != nil {
				return err
			}
			return a.inTx(ctx, event.ID, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `UPDATE invoices SET status='VOID',updated_at=now() WHERE order_id=$1 AND status='DRAFT'`, event.Data.OrderID)
				return err
			})
		default:
			return nil
		}
	})
	if err != nil {
		log.Printf("invoice payment consumer stopped: %v", err)
	}
}

func consumeRefunds(ctx context.Context, a *app, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.payments.v1", "invoicing-refunds-v1", func(ctx context.Context, raw []byte) error {
		var event contracts.Event[contracts.PaymentRefundedData]
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}
		if event.Type != contracts.PaymentRefunded || event.Data.OrderID == "" || event.Data.AmountMinor <= 0 {
			return nil
		}
		if event.Data.RefundReference == "" {
			event.Data.RefundReference = event.ID
		}
		return a.inTx(ctx, event.ID, func(tx pgx.Tx) error { return creditForRefund(ctx, tx, event.Data, event.CorrelationID) })
	})
	if err != nil {
		log.Printf("invoice refund consumer stopped: %v", err)
	}
}

func consumeSellers(ctx context.Context, a *app, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "marketplace.sellers.v1", "invoicing-sellers-v1", func(ctx context.Context, raw []byte) error {
		var event contracts.Event[contracts.SellerData]
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}
		if event.Type != contracts.SellerApproved || event.Data.SellerID == "" {
			return nil
		}
		_, err := a.db.Exec(ctx, `INSERT INTO seller_profiles(seller_id,store_name,legal_name,tax_number,business_address)
			VALUES($1,$2,$3,$4,$5) ON CONFLICT(seller_id) DO UPDATE SET store_name=EXCLUDED.store_name,legal_name=EXCLUDED.legal_name,
			tax_number=EXCLUDED.tax_number,business_address=EXCLUDED.business_address,updated_at=now()`,
			event.Data.SellerID, event.Data.Name, event.Data.LegalName, event.Data.TaxNumber, event.Data.BusinessAddress)
		return err
	})
	if err != nil {
		log.Printf("invoice seller consumer stopped: %v", err)
	}
}

// inTx runs fn once per event inside one transaction (inbox deduplication).
func (a *app) inTx(ctx context.Context, eventID string, fn func(pgx.Tx) error) error {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, "INSERT INTO processed_events(event_id) VALUES($1) ON CONFLICT DO NOTHING", eventID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return tx.Commit(ctx)
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func relay(ctx context.Context, db *pgxpool.Pool, brokers []string) {
	eventbus.RunOutboxRelay(ctx, db, brokers)
}
