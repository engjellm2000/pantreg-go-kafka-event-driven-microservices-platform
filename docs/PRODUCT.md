# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

- Albanian-speaking customers browse products, manage a cart, check out, and track orders, invoices, returns, personal details, and saved delivery addresses.
- Sellers apply to join and manage their own listings after approval.
- Administrators review seller applications, product listings, and return requests, and manage the public homepage.

The exact primary geography and customer support model are not established in the repository.

## Product Purpose

ShopClass is an Albanian-language multi-seller e-commerce storefront. It connects customers with products from ShopClass and approved marketplace partners. Success means customers can find and purchase products with clear payment and order status, while sellers and administrators can complete their respective marketplace workflows.

## Positioning

ShopClass brings products from ShopClass and approved marketplace partners into one browsable catalog, showing each listing's seller and price so customers can choose with clear information.

## Operating Context

Customers browse and filter a public catalog, keep a browser-persisted cart, and may check out as a guest without creating an account. Payment choices include cash on delivery, hosted Raiffeisen card checkout when enabled, and installment-financing requests for NLB, Raiffeisen, TEB, and ProCredit. Installment choices are requests for bank review, not live bank approvals.

Registered customers can manage personal details, saved delivery addresses, and a wishlist synchronized to their account; checkout can prefill their contact details and use a selected saved address. Customers can inspect account orders, fulfilment, invoices, and return requests. Guests can track their order status from the checkout reference and browser-persisted tracking key. Sellers apply for approval; administrators moderate sellers and listings. Administrators can edit homepage sections and select catalog products without code changes, save and preview drafts, then publish the homepage.

The storefront can show recently viewed products from browser-local history. Product-page suggestions match catalog attributes such as category, seller, and price, and can prioritize products with at least five paid orders from that seller in the last 30 days. Popularity uses aggregated paid-order counts, not page views; customer identifiers and browsing activity are not used for recommendations.
Approved partner merchants have public storefront pages with their verified store name, profile image when available, and live catalog results.

If the live catalog is unavailable and sample products are shown, label them as examples and disable purchase actions so placeholder inventory cannot enter the cart.

## Capabilities and Constraints

- The storefront is Albanian-first and supports responsive web layouts.
- Homepage content is managed in the administrator interface with predefined section types, catalog-backed product selection, draft preview, and explicit publishing.
- Storefront catalog prices are denominated in EUR and displayed with localized euro formatting.
- Published catalog data separates product brand from seller and includes product name, description, structured details, source URL, price, currency, category, seller name, seller type, and up to 12 HTTPS product image URLs. Search results expose brand as a server-backed filter.
- Sellers may provide an optional higher comparison price for an offer; listing edits still require review, and the storefront shows a sale only when that comparison price is above the current price.
- Sellers may provide an optional delivery window of 1–60 business days; both bounds are required, listing review happens before publication, and the product page labels it as an estimate rather than a guarantee.
- Product and supplier claims must remain traceable: Apple Ireland prices are reference prices only and do not establish local supply, configuration, or reseller status.
- When the catalog is unavailable, the homepage displays clearly identified sample products.
- Product and seller claims must come from application data. Do not fabricate product specifications, reviews, guarantees, delivery estimates, customer counts, or merchant approvals.
- Show a promotion only when the catalog provides a comparison price higher than the current price; never infer a discount from the current price alone.
- Payment availability depends on service configuration. A selected installment option does not imply bank approval.
- Hosted payment-card details are entered with the payment provider; ShopClass does not store raw card numbers.
- Checkout validates price and stock with backend services; the cart is a convenience, not the authority for order totals.

## Brand Commitments

- Keep the ShopClass name and Albanian-first voice.
- The user requested an eye-comforting, light interface with heritage-inspired colors, minimal cart items, polished product and navigation surfaces, and refined hover details across the storefront, account, login, seller, and administration pages.
- Use a warm, old-money palette inspired by aged leather across the whole app: parchment, saddle, espresso, olive, oxblood, and aged brass, while preserving clear contrast and readable commerce states.

## Evidence on Hand

- Working source and flows: `web/app/`, seller, catalog, orders, payments, and fulfilment services.
- Current product records expose names, categories, prices, currencies, and merchant identity. The catalog supports up to 12 HTTPS image URLs per listing, but current records do not yet supply photos or descriptions.
- Existing UI contains example product data and unverified marketing statistics. Treat those as preview content, not evidence for commercial claims.

## Product Principles

- Show only product, seller, and service facts the system can verify.
- Make payment and order states understandable before and after purchase.
- Keep customer, seller, and administrator tasks distinct and easy to scan.
- Preserve keyboard, screen-reader, and small-screen operation.
