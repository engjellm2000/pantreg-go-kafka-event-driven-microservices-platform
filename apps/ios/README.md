# ShopClass iOS

SwiftUI foundation for the customer marketplace. The app is configured for iOS 17,
uses secure token storage and the gateway as its only network boundary in release builds.

The current screen reads `GET /v1/products` with a configurable release API origin.
Authentication, cart, checkout, fulfilment, invoices and notifications are added
through gateway clients that share a central session and correlation-ID policy.
