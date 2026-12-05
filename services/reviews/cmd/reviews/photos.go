package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/ids"
	"github.com/shopclass/commerce/platform/s3"
)

// Buyers' photos on reviews. The storefront checks each file, turns it
// upright, removes its metadata (a phone photo's GPS position among it) and
// converts it to WebP before sending it here; this service accepts only WebP
// of a bounded size from customers who received the product. Files share the
// S3-compatible storage of product photos, under reviews/<random>.webp, and
// are served at /media/reviews/<random>.webp. A photo appears on the product
// page only with its review, after an administrator approves it.
const (
	maxReviewPhotoBytes      = 3 << 20
	maxReviewPhotos          = 4
	maxReviewUploadsPerDay   = 20
	reviewPhotoURLPrefix     = "/media/reviews/"
	reviewPhotoKeyPrefix     = "reviews/"
	reviewPhotoContentType   = "image/webp"
	reviewPhotoCacheControl  = "public, max-age=31536000, immutable"
	unattachedPhotoGrace     = 24 * time.Hour
	unattachedPhotoBatch     = 500
	unattachedPhotoInterval  = 24 * time.Hour
	unattachedPhotoFirstRun  = 10 * time.Minute
	reviewPhotoAdvisoryLock  = 4_210_502
	reviewPhotosUnconfigured = "photo storage is not configured"
)

var reviewPhotoNamePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}\.webp$`)

// mediaStore is the part of the S3 client this service uses.
type mediaStore interface {
	Put(ctx context.Context, key, contentType string, body []byte) error
	Get(ctx context.Context, key string) (*http.Response, error)
	Delete(ctx context.Context, key string) error
}

func isWebP(body []byte) bool {
	return len(body) > 16 && bytes.Equal(body[0:4], []byte("RIFF")) && bytes.Equal(body[8:12], []byte("WEBP"))
}

// reviewPhotoKey returns the storage key of a /media/reviews/ URL, or "".
func reviewPhotoKey(photoURL string) string {
	name, ok := strings.CutPrefix(photoURL, reviewPhotoURLPrefix)
	if !ok || !reviewPhotoNamePattern.MatchString(name) {
		return ""
	}
	return reviewPhotoKeyPrefix + name
}

func reviewPhotoURL(key string) string {
	return reviewPhotoURLPrefix + strings.TrimPrefix(key, reviewPhotoKeyPrefix)
}

// uploadPhoto stores one photo for a review the customer is about to write
// (?productId=...) and returns its URL, to be listed in the review's photos.
func (s *service) uploadPhoto(w http.ResponseWriter, r *http.Request) {
	customerID := r.Header.Get("X-Customer-ID")
	if customerID == "" {
		httpx.Error(w, http.StatusUnauthorized, "authenticated customer is required")
		return
	}
	if s.media == nil {
		httpx.Error(w, http.StatusServiceUnavailable, reviewPhotosUnconfigured)
		return
	}
	productID := strings.TrimSpace(r.URL.Query().Get("productId"))
	if productID == "" || len(productID) > 160 {
		httpx.Error(w, http.StatusBadRequest, "productId is required")
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), reviewPhotoContentType) {
		httpx.Error(w, http.StatusUnsupportedMediaType, "photos must be uploaded as image/webp")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxReviewPhotoBytes+1))
	if err != nil || len(body) > maxReviewPhotoBytes {
		httpx.Error(w, http.StatusRequestEntityTooLarge, "a photo can be at most 3 MB")
		return
	}
	if !isWebP(body) {
		httpx.Error(w, http.StatusUnsupportedMediaType, "the file is not a WebP image")
		return
	}
	var purchased bool
	var uploadsToday int
	if err := s.db.QueryRow(r.Context(), `SELECT
		EXISTS(SELECT 1 FROM verified_purchases WHERE customer_id=$1 AND product_id=$2),
		(SELECT count(*) FROM review_media WHERE customer_id=$1 AND created_at > now() - interval '1 day')`,
		customerID, productID).Scan(&purchased, &uploadsToday); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "could not verify purchase")
		return
	}
	if !purchased {
		httpx.Error(w, http.StatusForbidden, "only customers who received this product may add photos")
		return
	}
	if uploadsToday >= maxReviewUploadsPerDay {
		httpx.Error(w, http.StatusTooManyRequests, "too many photos today; try again tomorrow")
		return
	}
	key := reviewPhotoKeyPrefix + ids.New() + ".webp"
	if err := s.media.Put(r.Context(), key, reviewPhotoContentType, body); err != nil {
		slog.Error("review photo upload failed", "error", err)
		httpx.Error(w, http.StatusBadGateway, "photo storage is unavailable")
		return
	}
	if _, err := s.db.Exec(r.Context(), `INSERT INTO review_media(object_key,customer_id,product_id,bytes) VALUES($1,$2,$3,$4)`,
		key, customerID, productID, len(body)); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "photo storage is unavailable")
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]string{"url": reviewPhotoURL(key)})
}

// attachPhotos links the uploaded photos (URLs from uploadPhoto, in order) to
// a new review inside its transaction. Each must be the customer's own,
// uploaded for this product and not yet used.
func attachPhotos(ctx context.Context, tx pgx.Tx, reviewID, customerID, productID string, photos []string) error {
	for position, photo := range photos {
		key := reviewPhotoKey(photo)
		tag, err := tx.Exec(ctx, `UPDATE review_media SET review_id=$1, position=$2
			WHERE object_key=$3 AND customer_id=$4 AND product_id=$5 AND review_id IS NULL`,
			reviewID, position, key, customerID, productID)
		if err != nil {
			return err
		}
		if key == "" || tag.RowsAffected() != 1 {
			return errInvalidPhoto
		}
	}
	return nil
}

var errInvalidPhoto = errors.New("invalid review photo")

// validPhotoList checks the photo URLs of a review request.
func validPhotoList(photos []string) bool {
	if len(photos) > maxReviewPhotos {
		return false
	}
	seen := map[string]bool{}
	for _, photo := range photos {
		if reviewPhotoKey(photo) == "" || seen[photo] {
			return false
		}
		seen[photo] = true
	}
	return true
}

// photosOf returns each review's photo URLs, in the order they were added.
func photosOf(ctx context.Context, db interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, reviewIDs []string) (map[string][]string, error) {
	photos := map[string][]string{}
	if len(reviewIDs) == 0 {
		return photos, nil
	}
	rows, err := db.Query(ctx, `SELECT review_id, object_key FROM review_media
		WHERE review_id = ANY($1) ORDER BY review_id, position`, reviewIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var reviewID, key string
		if err := rows.Scan(&reviewID, &key); err != nil {
			return nil, err
		}
		photos[reviewID] = append(photos[reviewID], reviewPhotoURL(key))
	}
	return photos, rows.Err()
}

// servePhoto streams a stored review photo. Names are random and unguessable;
// the product page lists only photos of approved reviews.
func (s *service) servePhoto(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !reviewPhotoNamePattern.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	if s.media == nil {
		httpx.Error(w, http.StatusServiceUnavailable, reviewPhotosUnconfigured)
		return
	}
	response, err := s.media.Get(r.Context(), reviewPhotoKeyPrefix+name)
	if errors.Is(err, s3.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		slog.Error("review photo read failed", "error", err)
		httpx.Error(w, http.StatusBadGateway, "photo storage is unavailable")
		return
	}
	defer response.Body.Close()
	w.Header().Set("Content-Type", reviewPhotoContentType)
	w.Header().Set("Cache-Control", reviewPhotoCacheControl)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if response.ContentLength > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(response.ContentLength, 10))
	}
	_, _ = io.Copy(w, response.Body)
}

// deleteUnattachedPhotosDaily removes uploads never attached to a review
// (the buyer changed their mind) once they are a day old. The file goes
// first, then its record, so a failed delete is retried the next day.
func (s *service) deleteUnattachedPhotosDaily(ctx context.Context) {
	timer := time.NewTimer(unattachedPhotoFirstRun)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		for {
			deleted, err := s.deleteUnattachedPhotos(ctx, time.Now().UTC())
			if err != nil {
				if ctx.Err() == nil {
					slog.Error("unattached review photo cleanup failed", "error", err)
				}
				break
			}
			if deleted > 0 {
				slog.Info("unattached review photos deleted", "count", deleted)
			}
			if deleted < unattachedPhotoBatch {
				break
			}
		}
		timer.Reset(unattachedPhotoInterval)
	}
}

func (s *service) deleteUnattachedPhotos(ctx context.Context, now time.Time) (int, error) {
	if s.media == nil {
		return 0, nil
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var locked bool
	if err := tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock($1)", reviewPhotoAdvisoryLock).Scan(&locked); err != nil || !locked {
		return 0, err
	}
	rows, err := tx.Query(ctx, `SELECT object_key FROM review_media
		WHERE review_id IS NULL AND created_at <= $1
		ORDER BY created_at LIMIT $2 FOR UPDATE SKIP LOCKED`, now.Add(-unattachedPhotoGrace), unattachedPhotoBatch)
	if err != nil {
		return 0, err
	}
	var keys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			rows.Close()
			return 0, err
		}
		keys = append(keys, key)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	deleted := make([]string, 0, len(keys))
	for _, key := range keys {
		if err := s.media.Delete(ctx, key); err != nil {
			slog.Warn("review photo not deleted; retried on the next run", "key", key, "error", err)
			continue
		}
		deleted = append(deleted, key)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM review_media WHERE object_key = ANY($1)", deleted); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	if len(keys) > 0 && len(deleted) == 0 {
		return 0, errors.New("photo storage refused every delete")
	}
	return len(deleted), nil
}

// ensurePhotoBucket creates the bucket, retrying while storage starts up.
func ensurePhotoBucket(ctx context.Context, store *s3.Client) {
	for attempt := 0; attempt < 30; attempt++ {
		if err := store.EnsureBucket(ctx); err == nil {
			return
		} else if attempt == 29 {
			slog.Error("photo bucket unavailable", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}
