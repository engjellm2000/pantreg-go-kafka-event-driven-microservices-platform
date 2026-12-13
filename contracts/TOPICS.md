# Kafka topic contract

| Topic | Producer | Consumers | Key | Retention |
|---|---|---|---|---|
| `commerce.catalog.v1` | catalog | search, storefront projection | product ID | 30 days |
| `commerce.inventory.v1` | inventory | orders, notifications | order ID | 30 days |
| `commerce.orders.v1` | orders | payments, inventory, order-processing, fulfilment, invoicing, notifications, fraud | order ID | 90 days |
| `commerce.checkout.v1` | checkout | orders | checkout ID | 30 days |
| `commerce.payments.v1` | payments | orders, inventory | order ID | 90 days |
| `commerce.order-processing.v1` | order-processing | notifications, analytics | order ID | 90 days |
| `commerce.fulfilment.v1` | fulfilment | notifications, analytics | order ID | 365 days |
| `commerce.cart.v1` | cart | pricing, analytics | cart ID | 30 days |
| `commerce.pricing.v1` | pricing | checkout, analytics | quote/price ID | 30 days |
| `commerce.notifications.v1` | identity, invoicing | notifications | request ID | 30 days |
| `commerce.invoicing.v1` | invoicing | analytics | order ID | 365 days |
| `commerce.reviews.v1` | reviews | none | review ID | 90 days |
| `commerce.commissions.v1` | commissions | settlements | commission ID | 90 days |
| `commerce.settlements.v1` | settlements | none | settlement ID | 365 days |
| `marketplace.sellers.v1` | sellers | catalog, notifications | seller ID | 90 days |
| `commerce.fraud.v1` | fraud | orders | order ID | 90 days |
| `commerce.audit.v1` | sellers, catalog, reviews, fraud, payments, fulfilment, settlements, pricing, identity | analytics | target ID | 365 days |

Every record is the JSON representation of `contracts.Event`. The topic's
schema version is encoded in the event type, not inferred from deployment
version. Producers may add optional fields; removing or changing meaning of a
field requires a new version. Consumers must persist an event ID in their
`processed_events` inbox in the same transaction as the projection or command
effect. `PaymentCaptured` is a provider fact consumed by Orders and Inventory;
only Orders emits `OrderPaid`, after both capture and whole-order inventory
confirmation, and only that authorization may advance fulfilment or invoice
issuance. `OrderFailed` closes pending payment work, while
`OrderPaymentCompensationRequired` records a late capture requiring manual
refund reconciliation.

The local Compose stack provisions these topics before starting services,
using one partition, a single replica, and the retention period shown above.
Production brokers should provision the same contract with environment-specific
replication, quotas, and access controls.

DLQs use `<topic>.dlq`. They retain the original key/value and add failure
metadata in headers: `x-original-topic`, `x-attempt`, `x-error`, and
`x-failed-at`. Replay is a privileged operation and uses the original event ID.
