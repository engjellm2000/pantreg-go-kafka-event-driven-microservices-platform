package main

import (
	"context"
	"log/slog"
)

// demoStock is the starting stock of each demo product when
// INVENTORY_SEED_DEMO_STOCK=true, so the demo catalogue a fresh development
// stack shows (CATALOG_SEED_DEMO_DATA) can be bought.
const demoStock = 50

// demoProductIDs are the products of the catalog's demo seed
// (services/catalog/cmd/catalog/seed/demo_catalog.sql); a test keeps the two
// in step.
var demoProductIDs = []string{
	"lattafa-khamrah",
	"lattafa-yara",
	"lattafa-asad",
	"lattafa-teriaq",
	"lattafa-angham",
	"maison-baroque-rouge",
	"apple-macbook-neo",
	"apple-macbook-air",
	"apple-macbook-pro",
	"apple-imac",
	"apple-mac-mini",
	"apple-mac-studio",
	"apple-studio-display",
	"apple-studio-display-xdr",
	"apple-iphone-duo",
	"apple-iphone-18-pro",
	"apple-iphone-air",
	"apple-iphone-17",
	"apple-iphone-17e",
	"apple-iphone-16",
	"apple-ipad-pro",
	"apple-ipad-air",
	"apple-ipad",
	"apple-ipad-mini",
	"apple-watch-series-12",
	"apple-watch-ultra-4",
	"apple-watch-se-3",
	"apple-airpods-5",
	"samsung-galaxy-s26-ultra-256",
	"samsung-galaxy-s26-256",
	"samsung-galaxy-buds4-pro",
	"lattafa-eclaire",
	"lattafa-khamrah-qahwa",
	"lattafa-fakhar-men",
	"samsung-galaxy-s26-ultra-512",
	"samsung-galaxy-s26-512",
	"lattafa-ana-abiyedh-rouge",
	"lattafa-musamam-white-intense",
	"lattafa-jasoor",
	"roborock-saros-10r",
	"ambiance-xmas-30-tree-180",
	"icandy-pip-stroller-black",
	"samsung-ue55u8092huxxh",
	"ikea-kallax-shelving-white-80275887",
	"logitech-mx-master-3s",
	"ikea-365-food-container-1l",
	"braun-air-fryer-43l",
	"nutribullet-nbf500dg-blender",
	"acer-nitro-v17-anv17-61-r3kd",
}

// seedDemoStock gives demo products that have no stock row yet demoStock
// units. Rows that exist are left alone, so a count a seller or admin set,
// including zero, survives restarts.
func seedDemoStock(ctx context.Context, s *service) error {
	tag, err := s.db.Exec(ctx, `INSERT INTO stock(product_id,on_hand,reserved)
		SELECT id, $2, 0 FROM unnest($1::text[]) AS id
		ON CONFLICT (product_id) DO NOTHING`, demoProductIDs, demoStock)
	if err != nil {
		return err
	}
	slog.Warn("demo stock seeded (INVENTORY_SEED_DEMO_STOCK=true); never enable in production", "added", tag.RowsAffected())
	return nil
}
