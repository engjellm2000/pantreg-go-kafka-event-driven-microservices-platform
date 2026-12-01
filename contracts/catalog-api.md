# Catalogue API: product and merchant data

Published product-list and product-detail endpoints expose product identity
separately from the seller:

- `brandName`: product's origin brand
- `description`: product description supplied by the catalog
- `details`: structured factual attributes for the product
- `sourceUrl`: source supporting the product information
- `merchantId`: stable merchant identifier
- `merchantName`: seller name shown to the customer
- `merchantType`: `OWN` for ShopClass or `PARTNER` for a verified merchant
- `category`: customer-facing hierarchical category path, with levels separated
  by ` > ` (for example `Teknologji > Kompjuterë > Laptopë`). Filtering by a
  parent path includes products assigned to its descendant categories.
- `imageUrls`: product image URLs

The public product list accepts `relatedTo=<published-product-id>` with the
usual `limit` parameter to return related products across the full catalogue.
Results are restricted to the source product's currency and products sharing
its category or merchant, then ranked by those matches and price proximity.
This mode does not accept `offset` or `cursor`.

Catalog derives merchant identity from the approved Sellers account. Listing
write requests must not accept `merchantId`, `merchantName`, or `merchantType`
from a browser. Seller listings may provide `brandName` and `description`;
merchant identity remains server-derived. Seller-created listings remain
drafts or pending review until an administrator approves publication.
Descriptions, structured details, images, and source links must be based on
verified catalog information.

Checkout must snapshot merchant identity for every order line. Orders spanning
multiple merchants require merchant-specific fulfilment groups and settlement;
they must not be modelled as one ambiguous shipment or payout.
