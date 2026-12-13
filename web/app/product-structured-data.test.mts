import assert from "node:assert/strict";
import test from "node:test";
import { jsonLd, productStructuredData } from "./product-structured-data.ts";

const product = {
  id: "tv-55", sku: "TV-55", name: "Televizor 55", priceMinor: 32900, currency: "EUR", merchantName: "Pantreg",
  imageUrls: ["https://cdn.example/tv.webp", "/local.png"], brandName: "Samsung", description: "Ekran 4K",
  category: "Teknologji > Audio & video > Televizorë", merchantType: "OWN" as const,
};

test("product data carries price, availability, seller and absolute images", () => {
  const data = productStructuredData(product, { baseUrl: "https://pantreg.example", availability: "in_stock" });
  assert.equal(data.offers.price, "329.00");
  assert.equal(data.offers.priceCurrency, "EUR");
  assert.equal(data.offers.availability, "https://schema.org/InStock");
  assert.equal(data.url, "https://pantreg.example/products/tv-55");
  assert.deepEqual(data.image, ["https://cdn.example/tv.webp"]);
  assert.equal("aggregateRating" in data, false);
});

test("unknown stock and empty ratings are left out, real ratings included", () => {
  const unknown = productStructuredData(product, { baseUrl: "https://pantreg.example", availability: "unknown", rating: { average: 0, count: 0 } });
  assert.equal("availability" in unknown.offers, false);
  assert.equal("aggregateRating" in unknown, false);
  const rated = productStructuredData(product, { baseUrl: "https://pantreg.example", availability: "out_of_stock", rating: { average: 4.25, count: 8 } });
  assert.equal(rated.offers.availability, "https://schema.org/OutOfStock");
  assert.deepEqual(rated.aggregateRating, { "@type": "AggregateRating", ratingValue: "4.3", reviewCount: 8, bestRating: "5", worstRating: "1" });
});

test("jsonLd cannot close the script tag", () => {
  assert.equal(jsonLd({ name: "</script><b>" }).includes("</script>"), false);
});
