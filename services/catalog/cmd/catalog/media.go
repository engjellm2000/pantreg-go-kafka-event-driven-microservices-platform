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

	"github.com/shopclass/commerce/platform/httpx"
	"github.com/shopclass/commerce/platform/ids"
	"github.com/shopclass/commerce/platform/s3"
)

// Product photos sellers upload. The storefront checks each file, turns it
// upright, removes its metadata (a phone photo's GPS position among it) and
// converts it to WebP of at most 2000px before sending it here; this service
// accepts only WebP of a bounded size, because a seller can also call the API
// directly. Files are stored in S3-compatible storage under
// products/<seller>/<random>.webp and served at /media/<that key>, with names
// that never change, so they are cached for a year.
const (
	maxMediaBytes         = 3 << 20
	maxMediaPerSeller     = 2000
	mediaURLPrefix        = "/media/"
	mediaCacheControl     = "public, max-age=31536000, immutable"
	mediaContentType      = "image/webp"
	mediaKeyPrefix        = "products/"
	mediaUnavailableError = "photo storage is not configured"
)

// mediaKeyPattern is the only shape of key this service writes or serves.
var mediaKeyPattern = regexp.MustCompile(`^products/[A-Za-z0-9_-]{1,64}/[A-Za-z0-9_-]{8,64}\.webp$`)

// mediaStore is the part of the S3 client the handlers use.
type mediaStore interface {
	Put(ctx context.Context, key, contentType string, body []byte) error
	Get(ctx context.Context, key string) (*http.Response, error)
	Delete(ctx context.Context, key string) error
}

// Photos no listing (and no homepage content) uses are deleted once a day:
// one a seller removed from a listing, or uploaded for a listing that was
// never saved. A photo is kept for unusedMediaGrace after upload, so a
// listing still being written does not lose its photos.
const (
	unusedMediaGrace        = 24 * time.Hour
	unusedMediaBatch        = 500
	unusedMediaFirstRun     = 10 * time.Minute
	unusedMediaInterval     = 24 * time.Hour
	unusedMediaAdvisoryLock = 4_210_501 // one replica runs the cleanup at a time
)

func (c *catalog) cleanUpUnusedMediaDaily(ctx context.Context) {
	timer := time.NewTimer(unusedMediaFirstRun)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		for {
			deleted, err := c.deleteUnusedMedia(ctx, time.Now().UTC())
			if err != nil {
				if ctx.Err() == nil {
					slog.Error("unused photo cleanup failed", "error", err)
				}
				break
			}
			if deleted > 0 {
				slog.Info("unused photos deleted", "count", deleted)
			}
			if deleted < unusedMediaBatch {
				break
			}
		}
		timer.Reset(unusedMediaInterval)
	}
}

// deleteUnusedMedia deletes up to unusedMediaBatch unused photos uploaded
// before now-unusedMediaGrace: first the file, then its record, so a failed
// delete is retried on the next run instead of leaving a file nobody tracks.
func (c *catalog) deleteUnusedMedia(ctx context.Context, now time.Time) (int, error) {
	if c.media == nil {
		return 0, nil
	}
	tx, err := c.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var locked bool
	if err := tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock($1)", unusedMediaAdvisoryLock).Scan(&locked); err != nil || !locked {
		return 0, err
	}
	rows, err := tx.Query(ctx, `SELECT m.object_key FROM product_media m
		WHERE m.created_at <= $1
		  AND NOT EXISTS (SELECT 1 FROM products p WHERE p.image_urls ? ($2 || m.object_key))
		  AND NOT EXISTS (SELECT 1 FROM homepage_content h
		      WHERE strpos(COALESCE(h.draft_config::text,'') || COALESCE(h.published_config::text,''), m.object_key) > 0)
		ORDER BY m.created_at LIMIT $3 FOR UPDATE OF m SKIP LOCKED`,
		now.Add(-unusedMediaGrace), mediaURLPrefix, unusedMediaBatch)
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
		if err := c.media.Delete(ctx, key); err != nil {
			slog.Warn("unused photo not deleted; retried on the next run", "key", key, "error", err)
			continue
		}
		deleted = append(deleted, key)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM product_media WHERE object_key = ANY($1)", deleted); err != nil {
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

// isWebP checks the RIFF/WEBP container header, not the file's claimed type.
func isWebP(body []byte) bool {
	return len(body) > 16 && bytes.Equal(body[0:4], []byte("RIFF")) && bytes.Equal(body[8:12], []byte("WEBP"))
}

// ownMediaKey returns the storage key of a /media/ URL that belongs to the
// given seller, or "" when the URL is not one of theirs.
func ownMediaKey(imageURL, sellerID string) string {
	key, ok := strings.CutPrefix(imageURL, mediaURLPrefix)
	if !ok || !mediaKeyPattern.MatchString(key) || !strings.HasPrefix(key, mediaKeyPrefix+sellerID+"/") {
		return ""
	}
	return key
}

// uploadMedia stores one photo for the signed-in seller and returns its URL.
func (c *catalog) uploadMedia(w http.ResponseWriter, r *http.Request) {
	if c.media == nil {
		httpx.Error(w, http.StatusServiceUnavailable, mediaUnavailableError)
		return
	}
	seller, err := c.resolveSeller(r)
	if err != nil {
		httpx.Error(w, http.StatusForbidden, err.Error())
		return
	}
	if !mediaKeyPattern.MatchString(mediaKeyPrefix + seller.ID + "/xxxxxxxx.webp") {
		httpx.Error(w, http.StatusForbidden, "seller identity cannot own photos")
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), mediaContentType) {
		httpx.Error(w, http.StatusUnsupportedMediaType, "photos must be uploaded as image/webp")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxMediaBytes+1))
	if err != nil || len(body) > maxMediaBytes {
		httpx.Error(w, http.StatusRequestEntityTooLarge, "a photo can be at most 3 MB")
		return
	}
	if !isWebP(body) {
		httpx.Error(w, http.StatusUnsupportedMediaType, "the file is not a WebP image")
		return
	}
	var count int
	if err := c.db.QueryRow(r.Context(), "SELECT count(*) FROM product_media WHERE seller_id=$1", seller.ID).Scan(&count); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "photo storage is unavailable")
		return
	}
	if count >= maxMediaPerSeller {
		httpx.Error(w, http.StatusConflict, "the photo limit for this shop is reached")
		return
	}
	key := mediaKeyPrefix + seller.ID + "/" + ids.New() + ".webp"
	if err := c.media.Put(r.Context(), key, mediaContentType, body); err != nil {
		slog.Error("photo upload failed", "error", err)
		httpx.Error(w, http.StatusBadGateway, "photo storage is unavailable")
		return
	}
	if _, err := c.db.Exec(r.Context(), "INSERT INTO product_media(object_key,seller_id,bytes) VALUES($1,$2,$3)",
		key, seller.ID, len(body)); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "photo storage is unavailable")
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]string{"url": mediaURLPrefix + key})
}

// serveMedia streams a stored photo. Public: listings show them to everyone.
func (c *catalog) serveMedia(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	if !mediaKeyPattern.MatchString(key) {
		http.NotFound(w, r)
		return
	}
	if c.media == nil {
		httpx.Error(w, http.StatusServiceUnavailable, mediaUnavailableError)
		return
	}
	response, err := c.media.Get(r.Context(), key)
	if errors.Is(err, s3.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		slog.Error("photo read failed", "error", err)
		httpx.Error(w, http.StatusBadGateway, "photo storage is unavailable")
		return
	}
	defer response.Body.Close()
	w.Header().Set("Content-Type", mediaContentType)
	w.Header().Set("Cache-Control", mediaCacheControl)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if response.ContentLength > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(response.ContentLength, 10))
	}
	_, _ = io.Copy(w, response.Body)
}

// ensureMediaBucket creates the bucket, retrying while storage starts up.
func ensureMediaBucket(ctx context.Context, store *s3.Client) {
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
