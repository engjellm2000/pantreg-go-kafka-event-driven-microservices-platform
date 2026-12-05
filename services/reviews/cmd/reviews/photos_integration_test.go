//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shopclass/commerce/platform/s3"
	"github.com/shopclass/commerce/platform/testdb"
)

type memoryStore map[string][]byte

func (m memoryStore) Put(_ context.Context, key, _ string, body []byte) error {
	m[key] = append([]byte(nil), body...)
	return nil
}

func (m memoryStore) Get(_ context.Context, key string) (*http.Response, error) {
	body, ok := m[key]
	if !ok {
		return nil, s3.ErrNotFound
	}
	return &http.Response{StatusCode: 200, Body: httpBody(body), ContentLength: int64(len(body))}, nil
}

func (m memoryStore) Delete(_ context.Context, key string) error {
	delete(m, key)
	return nil
}

type readCloser struct{ *bytes.Reader }

func (readCloser) Close() error { return nil }

func httpBody(body []byte) readCloser { return readCloser{bytes.NewReader(body)} }

var webp = []byte("RIFF\x10\x00\x00\x00WEBPVP8 data")

// A buyer uploads photos, attaches them to a review, and they appear on the
// product page only after approval; nobody can use another buyer's photo.
func TestReviewPhotosFromUploadToApproval(t *testing.T) {
	ctx := context.Background()
	store := memoryStore{}
	s := &service{db: testdb.New(t, migrations, "migrations"), media: store}
	for _, statement := range []string{
		`INSERT INTO verified_purchases(customer_id,product_id,order_id) VALUES('buyer','p1','o1'),('other','p1','o2')`,
	} {
		if _, err := s.db.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	call := func(handler http.HandlerFunc, method, target, customer, role string, body []byte, contentType string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, target, bytes.NewReader(body))
		if customer != "" {
			request.Header.Set("X-Customer-ID", customer)
		}
		if role != "" {
			request.Header.Set("X-Principal-Role", role)
		}
		request.Header.Set("Content-Type", contentType)
		recorder := httptest.NewRecorder()
		handler(recorder, request)
		return recorder
	}
	upload := func(customer, product string) (int, string) {
		t.Helper()
		recorder := call(s.uploadPhoto, http.MethodPost, "/v1/reviews/media?productId="+product, customer, "", webp, "image/webp")
		var body struct{ URL string }
		_ = json.Unmarshal(recorder.Body.Bytes(), &body)
		return recorder.Code, body.URL
	}

	if code, _ := upload("buyer", "p2"); code != http.StatusForbidden {
		t.Fatalf("upload for a product not received: %d, want 403", code)
	}
	if code := call(s.uploadPhoto, http.MethodPost, "/v1/reviews/media?productId=p1", "buyer", "", []byte("not an image at all"), "image/webp").Code; code != http.StatusUnsupportedMediaType {
		t.Fatalf("non-WebP upload: %d, want 415", code)
	}
	_, first := upload("buyer", "p1")
	_, second := upload("buyer", "p1")
	_, othersPhoto := upload("other", "p1")
	_, unused := upload("buyer", "p1")
	if !strings.HasPrefix(first, "/media/reviews/") || len(store) != 4 {
		t.Fatalf("uploads: url %q, %d stored", first, len(store))
	}

	submit := func(photos ...string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]any{"productId": "p1", "rating": 5, "body": "Shumë i mirë", "photos": photos})
		return call(s.submit, http.MethodPost, "/v1/reviews", "buyer", "", body, "application/json")
	}
	if code := submit(first, othersPhoto).Code; code != http.StatusBadRequest {
		t.Fatalf("review with another buyer's photo: %d, want 400", code)
	}
	created := submit(second, first)
	var review struct{ ID string }
	if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &review) != nil {
		t.Fatalf("submit: %d %s", created.Code, created.Body.String())
	}

	productPhotos := func() []string {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/v1/reviews/product/p1", nil)
		request.SetPathValue("productId", "p1")
		s.list(recorder, request)
		var body struct{ Items []struct{ Photos []string } }
		_ = json.Unmarshal(recorder.Body.Bytes(), &body)
		if len(body.Items) == 0 {
			return nil
		}
		return body.Items[0].Photos
	}
	if photos := productPhotos(); photos != nil {
		t.Fatalf("photos of an unapproved review are public: %v", photos)
	}
	var queue struct{ Items []struct{ Photos []string } }
	if recorder := call(s.pending, http.MethodGet, "/v1/admin/reviews", "", "ADMIN", nil, ""); recorder.Code != 200 ||
		json.Unmarshal(recorder.Body.Bytes(), &queue) != nil || len(queue.Items) != 1 || len(queue.Items[0].Photos) != 2 {
		t.Fatalf("moderation queue: %d %s", recorder.Code, recorder.Body.String())
	}
	if code := call(s.pending, http.MethodGet, "/v1/admin/reviews", "buyer", "", nil, "").Code; code != http.StatusForbidden {
		t.Fatalf("queue for a customer: %d, want 403", code)
	}
	moderation := httptest.NewRequest(http.MethodPatch, "/v1/admin/reviews/"+review.ID, strings.NewReader(`{"status":"APPROVED"}`))
	moderation.SetPathValue("id", review.ID)
	moderation.Header.Set("X-Principal-Role", "ADMIN")
	s.moderate(httptest.NewRecorder(), moderation)
	if photos := productPhotos(); len(photos) != 2 || photos[0] != second || photos[1] != first {
		t.Fatalf("approved review photos = %v, want [%s %s] in the order given", photos, second, first)
	}

	// Unattached uploads go after a day; attached ones stay.
	if _, err := s.db.Exec(ctx, `UPDATE review_media SET created_at=now()-interval '2 days'`); err != nil {
		t.Fatal(err)
	}
	if deleted, err := s.deleteUnattachedPhotos(ctx, time.Now().UTC()); err != nil || deleted != 2 {
		t.Fatalf("cleanup deleted %d, %v; want the unused and the other buyer's unattached photo", deleted, err)
	}
	if _, ok := store[reviewPhotoKey(unused)]; ok {
		t.Fatal("the unused upload should be deleted")
	}
	if _, ok := store[reviewPhotoKey(first)]; !ok {
		t.Fatal("an attached photo must be kept")
	}
}
