//go:build integration

package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shopclass/commerce/platform/testdb"
)

// refusingStore fails deletes of one key, like storage that is briefly down.
type refusingStore struct {
	memoryStore
	refuse string
}

func (s refusingStore) Delete(ctx context.Context, key string) error {
	if key == s.refuse {
		return errors.New("storage unavailable")
	}
	return s.memoryStore.Delete(ctx, key)
}

func TestUnusedPhotosAreDeletedAfterTheGracePeriod(t *testing.T) {
	ctx := context.Background()
	const (
		used      = "products/s1/used00000001.webp"
		onHome    = "products/s1/homepage0001.webp"
		removed   = "products/s1/removed00001.webp"
		fresh     = "products/s1/fresh0000001.webp"
		refused   = "products/s1/refused00001.webp"
		otherShop = "products/s2/unused00001.webp"
	)
	store := memoryStore{}
	for _, key := range []string{used, onHome, removed, fresh, refused, otherShop} {
		store[key] = []byte("RIFFxxxxWEBP")
	}
	c := &catalog{db: testdb.New(t, migrations, "migrations"), media: refusingStore{store, refused}}
	now := time.Now().UTC()
	for _, statement := range []string{
		`INSERT INTO products(id,sku,name,price_minor,currency,image_urls) VALUES('p1','SKU-1','Ora',1000,'EUR','["/media/` + used + `","https://cdn.example/a.jpg"]')`,
		`INSERT INTO homepage_content(id,draft_config) VALUES(1,'{"banner":{"imageUrl":"/media/` + onHome + `"}}')`,
	} {
		if _, err := c.db.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	for key, uploaded := range map[string]time.Time{
		used: now.Add(-72 * time.Hour), onHome: now.Add(-72 * time.Hour), removed: now.Add(-72 * time.Hour),
		fresh: now.Add(-time.Hour), refused: now.Add(-72 * time.Hour), otherShop: now.Add(-25 * time.Hour),
	} {
		if _, err := c.db.Exec(ctx, `INSERT INTO product_media(object_key,seller_id,bytes,created_at) VALUES($1,'s',12,$2)`, key, uploaded); err != nil {
			t.Fatal(err)
		}
	}

	deleted, err := c.deleteUnusedMedia(ctx, now)
	if err != nil || deleted != 2 {
		t.Fatalf("deleted %d, %v; want the removed photo and the other shop's unused one", deleted, err)
	}
	for key, want := range map[string]bool{used: true, onHome: true, fresh: true, refused: true, removed: false, otherShop: false} {
		if _, ok := store[key]; ok != want {
			t.Errorf("file %s kept = %v, want %v", key, ok, want)
		}
		var count int
		if err := c.db.QueryRow(ctx, "SELECT count(*) FROM product_media WHERE object_key=$1", key).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if (count == 1) != want {
			t.Errorf("record %s kept = %v, want %v", key, count == 1, want)
		}
	}

	// The refused one is retried on the next run once storage works again.
	c.media = store
	if deleted, err := c.deleteUnusedMedia(ctx, now); err != nil || deleted != 1 {
		t.Fatalf("second run deleted %d, %v; want the photo storage refused before", deleted, err)
	}
	if _, ok := store[refused]; ok {
		t.Fatal("the refused photo should be deleted on the second run")
	}
}
