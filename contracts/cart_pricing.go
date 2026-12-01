package contracts

type CartLineData struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

type CartUpdatedData struct {
	CartID     string         `json:"cartId"`
	CustomerID string         `json:"customerId"`
	Lines      []CartLineData `json:"lines"`
	Currency   string         `json:"currency"`
}

type PricePublishedData struct {
	ProductID  string `json:"productId"`
	Currency   string `json:"currency"`
	PriceMinor int64  `json:"priceMinor"`
}

type QuoteLineData struct {
	ProductID    string `json:"productId"`
	Quantity     int    `json:"quantity"`
	UnitMinor    int64  `json:"unitMinor"`
	LineMinor    int64  `json:"lineMinor"`
	MerchantID   string `json:"merchantId,omitempty"`
	MerchantName string `json:"merchantName,omitempty"`
	MerchantType string `json:"merchantType,omitempty"`
}

type QuoteCreatedData struct {
	QuoteID    string          `json:"quoteId"`
	CartID     string          `json:"cartId"`
	CustomerID string          `json:"customerId"`
	Currency   string          `json:"currency"`
	TotalMinor int64           `json:"totalMinor"`
	ExpiresAt  string          `json:"expiresAt"`
	Lines      []QuoteLineData `json:"lines"`
}
