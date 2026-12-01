/**
 * Catalog listing IDs are 32 lowercase hex characters (platform/ids). Older
 * UUID-shaped IDs are accepted for compatibility.
 */
export function isListingId(value: string) {
  return /^[0-9a-f]{32}$/.test(value) ||
    /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(value);
}
