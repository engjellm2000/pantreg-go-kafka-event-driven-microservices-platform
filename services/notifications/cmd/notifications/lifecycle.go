package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/contracts"
	"github.com/shopclass/commerce/platform/eventbus"
	"github.com/shopclass/commerce/platform/ordertracking"
)

// Transactional lifecycle emails. Each email's delivery key is
// "<template>:<source event id>", so redelivered events never send twice.

type orderContact struct {
	Email, Name, Currency string
	TotalMinor            int64
	CustomerID            string
}

func shortOrder(orderID string) string {
	if len(orderID) > 8 {
		orderID = orderID[:8]
	}
	return "#" + strings.ToUpper(orderID)
}

func money(minor int64, currency string) string {
	return fmt.Sprintf("%d,%02d %s", minor/100, minor%100, currency)
}

func accountURL() string {
	return strings.TrimRight(os.Getenv("APP_PUBLIC_URL"), "/") + "/account"
}

// orderURL is where an order email sends the customer. Guests have no account
// to sign in to, so they get a signed tracking link to that one order (valid
// for ordertracking.Lifetime); customers with an account, and every order
// when ORDER_TRACKING_SECRET is not set, get the account page.
func orderURL(orderID, customerID string, now time.Time) string {
	return guestLink(orderID, customerID, now, ordertracking.Sign)
}

// orderDocumentsURL is orderURL for the emails a guest needs once the order
// is delivered (delivered, refund): the link also downloads its invoices and
// credit notes and requests a return.
func orderDocumentsURL(orderID, customerID string, now time.Time) string {
	return guestLink(orderID, customerID, now, ordertracking.SignDocuments)
}

// deliveredText is the delivered email's message. A guest's link is a
// documents link: the return request is made from it, as there is no account.
func deliveredText(orderID string, contact orderContact, now time.Time) string {
	text := fmt.Sprintf("Porosia %s (%s) u dorëzua. Faleminderit që bleve në ShopClass! ",
		shortOrder(orderID), money(contact.TotalMinor, contact.Currency))
	link := orderDocumentsURL(orderID, contact.CustomerID, now)
	if link == accountURL() {
		return text + "Ke 14 ditë për të kërkuar kthim nga llogaria jote.\n\nDetajet: " + link
	}
	return text + "Ke 14 ditë për të kërkuar kthim. Faturat dhe kërkesa për kthim: " + link
}

func guestLink(orderID, customerID string, now time.Time, sign func(string, string, time.Time) string) string {
	secret := ordertracking.Secret()
	if secret == "" || !strings.HasPrefix(customerID, "guest-") {
		return accountURL()
	}
	return strings.TrimRight(os.Getenv("APP_PUBLIC_URL"), "/") + "/orders/track?t=" +
		url.QueryEscape(sign(secret, orderID, now.Add(ordertracking.Lifetime)))
}

// enqueue stores one email for delivery, idempotently.
func enqueue(ctx context.Context, tx pgx.Tx, key, recipient, subject, body string) error {
	if !validAddress(recipient) {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO email_deliveries(event_id,recipient,subject,body,status) VALUES($1,$2,$3,$4,'QUEUED')
		ON CONFLICT(event_id) DO NOTHING`, key, recipient, subject, body)
	return err
}

func (a *app) withEvent(ctx context.Context, eventID string, fn func(pgx.Tx) error) error {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, "INSERT INTO delivered_events(event_id) VALUES($1) ON CONFLICT DO NOTHING", "lifecycle:"+eventID)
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

func contactFor(ctx context.Context, tx pgx.Tx, orderID string) (orderContact, bool, error) {
	var c orderContact
	err := tx.QueryRow(ctx, `SELECT email,name,total_minor,currency,COALESCE(customer_id,'') FROM order_contacts WHERE order_id=$1`, orderID).
		Scan(&c.Email, &c.Name, &c.TotalMinor, &c.Currency, &c.CustomerID)
	if err == pgx.ErrNoRows {
		return c, false, nil
	}
	return c, err == nil, err
}

func greeting(name string) string {
	if strings.TrimSpace(name) == "" {
		return "Përshëndetje,"
	}
	return "Përshëndetje " + strings.Fields(name)[0] + ","
}

func consumeOrderLifecycle(ctx context.Context, a *app, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.orders.v1", "notifications-orders-v1", func(ctx context.Context, raw []byte) error {
		var envelope contracts.Event[json.RawMessage]
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return err
		}
		var order struct {
			OrderID string `json:"orderId"`
			Reason  string `json:"reason"`
		}
		_ = json.Unmarshal(envelope.Data, &order)
		switch envelope.Type {
		case contracts.OrderPlaced:
			var placed contracts.OrderPlacedData
			if err := json.Unmarshal(envelope.Data, &placed); err != nil {
				return err
			}
			return a.withEvent(ctx, envelope.ID, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, `INSERT INTO order_contacts(order_id,email,name,total_minor,currency,customer_id) VALUES($1,$2,$3,$4,$5,NULLIF($6,''))
					ON CONFLICT(order_id) DO NOTHING`, placed.OrderID, placed.Contact.Email, placed.Contact.Name,
					placed.TotalMinor, strings.ToUpper(placed.Currency), placed.CustomerID); err != nil {
					return err
				}
				lines := []string{}
				for _, line := range placed.Lines {
					name := line.Name
					if name == "" {
						name = line.ProductID
					}
					lines = append(lines, fmt.Sprintf("  %d × %s", line.Quantity, name))
				}
				return enqueue(ctx, tx, "order-placed:"+envelope.ID, placed.Contact.Email,
					"Porosia "+shortOrder(placed.OrderID)+" u pranua | ShopClass",
					greeting(placed.Contact.Name)+"\n\nE pranuam porosinë "+shortOrder(placed.OrderID)+":\n"+strings.Join(lines, "\n")+
						"\n\nGjithsej: "+money(placed.TotalMinor, strings.ToUpper(placed.Currency))+
						"\nDo të të njoftojmë kur të konfirmohet dhe të niset.\n\nNdiq porosinë: "+orderURL(placed.OrderID, placed.CustomerID, time.Now()))
			})
		case contracts.OrderConfirmed:
			return a.orderEmail(ctx, envelope.ID, order.OrderID, "order-confirmed", "Porosia %s u konfirmua | ShopClass",
				"Porosia %s u konfirmua dhe po përgatitet për dërgim. Pagesa bëhet në dorëzim: %s.")
		case contracts.OrderPaid:
			return a.orderEmail(ctx, envelope.ID, order.OrderID, "order-paid", "Pagesa për porosinë %s u konfirmua | ShopClass",
				"Pagesa për porosinë %s (%s) u konfirmua. Fatura do të jetë në llogarinë tënde.")
		case contracts.OrderCancelled:
			return a.orderEmail(ctx, envelope.ID, order.OrderID, "order-cancelled", "Porosia %s u anulua | ShopClass",
				"Porosia %s (%s) u anulua. Nëse ke paguar me kartë, rimbursimi bëhet në të njëjtën kartë.")
		case contracts.OrderFailed:
			return a.orderEmail(ctx, envelope.ID, order.OrderID, "order-failed", "Porosia %s nuk u përfundua | ShopClass",
				"Fatkeqësisht porosia %s (%s) nuk u përfundua (p.sh. artikulli nuk është më në stok). Nuk të është tarifuar asgjë.")
		default:
			return nil
		}
	})
	if err != nil {
		log.Printf("order lifecycle notifications stopped: %v", err)
	}
}

// orderEmail sends a one-paragraph template; %s placeholders receive the
// order reference and total.
func (a *app) orderEmail(ctx context.Context, eventID, orderID, template, subject, body string) error {
	return a.withEvent(ctx, eventID, func(tx pgx.Tx) error {
		contact, ok, err := contactFor(ctx, tx, orderID)
		if err != nil || !ok {
			return err
		}
		text := fmt.Sprintf(body, shortOrder(orderID), money(contact.TotalMinor, contact.Currency))
		return enqueue(ctx, tx, template+":"+eventID, contact.Email, fmt.Sprintf(subject, shortOrder(orderID)),
			greeting(contact.Name)+"\n\n"+text+"\n\nDetajet: "+orderURL(orderID, contact.CustomerID, time.Now()))
	})
}

func consumeFulfilmentLifecycle(ctx context.Context, a *app, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.fulfilment.v1", "notifications-fulfilment-v1", func(ctx context.Context, raw []byte) error {
		var envelope contracts.Event[json.RawMessage]
		if err := json.Unmarshal(raw, &envelope); err != nil {
			return err
		}
		switch envelope.Type {
		case contracts.FulfilmentUpdated:
			var data contracts.FulfilmentData
			if err := json.Unmarshal(envelope.Data, &data); err != nil {
				return err
			}
			switch data.Status {
			case "DISPATCHED":
				return a.withEvent(ctx, envelope.ID, func(tx pgx.Tx) error {
					contact, ok, err := contactFor(ctx, tx, data.OrderID)
					if err != nil || !ok {
						return err
					}
					tracking := ""
					if data.TrackingNumber != "" {
						tracking = "\nKorrieri: " + data.Courier + "\nNumri i gjurmimit: " + data.TrackingNumber
					}
					return enqueue(ctx, tx, "shipment-dispatched:"+envelope.ID, contact.Email,
						"Porosia "+shortOrder(data.OrderID)+" u nis | ShopClass",
						greeting(contact.Name)+"\n\nNjë pako nga porosia "+shortOrder(data.OrderID)+" u nis drejt teje."+tracking+
							"\n\nNdiq dërgesën: "+orderURL(data.OrderID, contact.CustomerID, time.Now()))
				})
			case "READY":
				return a.withEvent(ctx, envelope.ID, func(tx pgx.Tx) error {
					var email, store string
					err := tx.QueryRow(ctx, `SELECT contact_email,store_name FROM seller_contacts WHERE seller_id=$1`, data.SellerID).Scan(&email, &store)
					if err == pgx.ErrNoRows {
						return nil
					}
					if err != nil {
						return err
					}
					items := []string{}
					for _, line := range data.Lines {
						name := line.Name
						if name == "" {
							name = line.ProductID
						}
						items = append(items, fmt.Sprintf("  %d × %s", line.Quantity, name))
					}
					return enqueue(ctx, tx, "seller-shipment-ready:"+envelope.ID, email,
						"Porosi e re për dërgim "+shortOrder(data.OrderID)+" | ShopClass",
						"Përshëndetje "+store+",\n\nKe një porosi të re gati për dërgim:\n"+strings.Join(items, "\n")+
							"\n\nShëno korrierin dhe numrin e gjurmimit te paneli i shitësit: "+
							strings.TrimRight(os.Getenv("APP_PUBLIC_URL"), "/")+"/seller")
				})
			}
			return nil
		case contracts.OrderDelivered:
			var data contracts.OrderDeliveredData
			if err := json.Unmarshal(envelope.Data, &data); err != nil {
				return err
			}
			return a.withEvent(ctx, envelope.ID, func(tx pgx.Tx) error {
				contact, ok, err := contactFor(ctx, tx, data.OrderID)
				if err != nil || !ok {
					return err
				}
				return enqueue(ctx, tx, "order-delivered:"+envelope.ID, contact.Email,
					fmt.Sprintf("Porosia %s u dorëzua | ShopClass", shortOrder(data.OrderID)),
					greeting(contact.Name)+"\n\n"+deliveredText(data.OrderID, contact, time.Now()))
			})
		case contracts.ReturnRequested, contracts.ReturnDecided, contracts.ReturnReceived:
			// ReturnReceivedData carries the same identifying fields.
			var data contracts.ReturnStatusData
			if err := json.Unmarshal(envelope.Data, &data); err != nil {
				return err
			}
			return a.withEvent(ctx, envelope.ID, func(tx pgx.Tx) error {
				contact, ok, err := contactFor(ctx, tx, data.OrderID)
				if err != nil || !ok {
					return err
				}
				subject, text, send := returnEmail(envelope.Type, data, contact, time.Now())
				if !send {
					return nil
				}
				return enqueue(ctx, tx, "return:"+envelope.ID, contact.Email, subject, greeting(contact.Name)+"\n\n"+text)
			})
		default:
			return nil
		}
	})
	if err != nil {
		log.Printf("fulfilment notifications stopped: %v", err)
	}
}

func consumePaymentLifecycle(ctx context.Context, a *app, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "commerce.payments.v1", "notifications-payments-v1", func(ctx context.Context, raw []byte) error {
		var event contracts.Event[contracts.PaymentRefundedData]
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}
		if event.Type != contracts.PaymentRefunded {
			return nil
		}
		return a.withEvent(ctx, event.ID, func(tx pgx.Tx) error {
			contact, ok, err := contactFor(ctx, tx, event.Data.OrderID)
			if err != nil || !ok {
				return err
			}
			return enqueue(ctx, tx, "payment-refunded:"+event.ID, contact.Email,
				"Rimbursimi për porosinë "+shortOrder(event.Data.OrderID)+" | ShopClass",
				greeting(contact.Name)+"\n\nU rimbursuan "+money(event.Data.AmountMinor, event.Data.Currency)+
					" për porosinë "+shortOrder(event.Data.OrderID)+". Detajet dhe nota e kreditit: "+orderDocumentsURL(event.Data.OrderID, contact.CustomerID, time.Now()))
		})
	})
	if err != nil {
		log.Printf("payment notifications stopped: %v", err)
	}
}

func consumeSellerContacts(ctx context.Context, a *app, brokers []string) {
	err := eventbus.Consume(ctx, brokers, "marketplace.sellers.v1", "notifications-sellers-v1", func(ctx context.Context, raw []byte) error {
		var event contracts.Event[contracts.SellerData]
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}
		if event.Type != contracts.SellerApproved || event.Data.SellerID == "" || event.Data.ContactEmail == "" {
			return nil
		}
		_, err := a.db.Exec(ctx, `INSERT INTO seller_contacts(seller_id,store_name,contact_email) VALUES($1,$2,$3)
			ON CONFLICT(seller_id) DO UPDATE SET store_name=EXCLUDED.store_name,contact_email=EXCLUDED.contact_email`,
			event.Data.SellerID, event.Data.Name, event.Data.ContactEmail)
		return err
	})
	if err != nil {
		log.Printf("seller contact projection stopped: %v", err)
	}
}

// consumeFraudAlerts tells operators (ADMIN_ALERT_EMAIL) that an order waits
// for manual fraud review; stock is held for INVENTORY_REVIEW_HOLD_HOURS.
func consumeFraudAlerts(ctx context.Context, a *app, brokers []string) {
	recipient := strings.TrimSpace(os.Getenv("ADMIN_ALERT_EMAIL"))
	if recipient == "" {
		log.Print("ADMIN_ALERT_EMAIL is not set; fraud review alerts are disabled")
		return
	}
	err := eventbus.Consume(ctx, brokers, "commerce.fraud.v1", "notifications-fraud-v1", func(ctx context.Context, raw []byte) error {
		var event contracts.Event[contracts.FraudAssessmentData]
		if err := json.Unmarshal(raw, &event); err != nil {
			return err
		}
		if event.Type != contracts.FraudAssessmentCompleted || event.Data.Decision != "REVIEW" {
			return nil
		}
		return a.withEvent(ctx, event.ID, func(tx pgx.Tx) error {
			return enqueue(ctx, tx, "fraud-review:"+event.ID, recipient,
				"Porosi për shqyrtim mashtrimi "+shortOrder(event.Data.OrderID),
				"Porosia "+event.Data.OrderID+" pret shqyrtim manual (rezultati "+fmt.Sprint(event.Data.Score)+
					", arsyet "+strings.Join(event.Data.ReasonCodes, ", ")+").\n\n"+
					strings.TrimRight(os.Getenv("APP_PUBLIC_URL"), "/")+"/admin")
		})
	})
	if err != nil {
		log.Printf("fraud alert notifications stopped: %v", err)
	}
}
