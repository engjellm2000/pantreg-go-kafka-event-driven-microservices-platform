package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopclass/commerce/platform/s3"
)

type memoryStore map[string][]byte

func (m memoryStore) Put(_ context.Context, key, _ string, body []byte) error {
	m[key] = append([]byte(nil), body...)
	return nil
}

func (m memoryStore) Delete(_ context.Context, key string) error {
	delete(m, key)
	return nil
}

func (m memoryStore) Get(_ context.Context, key string) (*http.Response, error) {
	body, ok := m[key]
	if !ok {
		return nil, s3.ErrNotFound
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body))}, nil
}

func TestWebPDetectionReadsTheHeader(t *testing.T) {
	webp := append([]byte("RIFF\x24\x00\x00\x00WEBPVP8 "), make([]byte, 20)...)
	if !isWebP(webp) {
		t.Fatal("a WebP header was not recognised")
	}
	for _, other := range [][]byte{[]byte("\xff\xd8\xff\xe0 JPEG data here....."), []byte("<svg xmlns=...>  </svg>"), webp[:10]} {
		if isWebP(other) {
			t.Fatalf("%q was taken for WebP", other)
		}
	}
}

// Stored photos are served with a year-long cache; anything outside the
// products/<seller>/<name>.webp shape is a 404 without touching storage.
func TestServeMedia(t *testing.T) {
	store := memoryStore{"products/seller1/0123456789abcdef.webp": []byte("RIFFxxxxWEBPdata")}
	c := &catalog{media: store}
	get := func(key string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, "/v1/media/"+key, nil)
		request.SetPathValue("key", key)
		recorder := httptest.NewRecorder()
		c.serveMedia(recorder, request)
		return recorder
	}
	ok := get("products/seller1/0123456789abcdef.webp")
	if ok.Code != 200 || ok.Body.String() != "RIFFxxxxWEBPdata" || ok.Header().Get("Content-Type") != "image/webp" ||
		!strings.Contains(ok.Header().Get("Cache-Control"), "immutable") || ok.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("served %d %q %v", ok.Code, ok.Body.String(), ok.Header())
	}
	for _, key := range []string{"products/seller1/missing0000000.webp", "products/../etc/passwd", "other/seller1/0123456789abcdef.webp"} {
		if got := get(key).Code; got != http.StatusNotFound {
			t.Fatalf("%s: %d, want 404", key, got)
		}
	}
}
