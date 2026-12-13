-- Development/demo catalogue. Applied only when CATALOG_SEED_DEMO_DATA=true.
-- Never enable in production: it upserts third-party brand listings and
-- overwrites edits to these rows on every start.
DELETE FROM products WHERE sku LIKE 'checkout-smoke-%';
DELETE FROM products WHERE id IN (
  'own-01',
  'partner-01',
  'partner-02',
  'partner-03',
  'own-02',
  'partner-04'
);

INSERT INTO products(id,sku,name,price_minor,currency,merchant_id,merchant_name,merchant_type,category,image_urls,published)
VALUES
  ('lattafa-khamrah','LAT-KHAMRAH-75805','Khamrah',3990,'EUR','lattafa','Lattafa','PARTNER','Parfum','["https://fimgs.net/mdimg/perfume/375x500.75805.jpg"]'::jsonb,true),
  ('lattafa-yara','LAT-YARA-76880','Yara',3490,'EUR','lattafa','Lattafa','PARTNER','Parfum','["https://fimgs.net/mdimg/perfume/375x500.76880.jpg"]'::jsonb,true),
  ('lattafa-asad','LAT-ASAD-72821','Asad',3790,'EUR','lattafa','Lattafa','PARTNER','Parfum','["https://fimgs.net/mdimg/perfume/375x500.72821.jpg"]'::jsonb,true),
  ('lattafa-teriaq','LAT-TERIAQ-89850','Teriaq',4490,'EUR','lattafa','Lattafa','PARTNER','Parfum','["https://fimgs.net/mdimg/perfume/375x500.89850.jpg"]'::jsonb,true),
  ('lattafa-angham','LAT-ANGHAM-96768','Angham',4990,'EUR','lattafa','Lattafa','PARTNER','Parfum','["https://fimgs.net/mdimg/perfume/375x500.96768.jpg"]'::jsonb,true),
  ('maison-baroque-rouge','MAH-BAROQUE-89849','Baroque Rouge 540',4590,'EUR','maison-alhambra','Maison Alhambra','PARTNER','Parfum','["https://fimgs.net/mdimg/perfume/375x500.89849.jpg"]'::jsonb,true)
ON CONFLICT (id) DO UPDATE SET
  sku=EXCLUDED.sku,
  name=EXCLUDED.name,
  price_minor=EXCLUDED.price_minor,
  currency=EXCLUDED.currency,
  merchant_id=EXCLUDED.merchant_id,
  merchant_name=EXCLUDED.merchant_name,
  merchant_type=EXCLUDED.merchant_type,
  category=EXCLUDED.category,
  image_urls=EXCLUDED.image_urls,
  published=EXCLUDED.published,
  updated_at=now();

UPDATE products
SET brand_name = CASE id
    WHEN 'lattafa-khamrah' THEN 'Lattafa Perfumes'
    WHEN 'lattafa-yara' THEN 'Lattafa Perfumes'
    WHEN 'lattafa-asad' THEN 'Lattafa Perfumes'
    WHEN 'lattafa-teriaq' THEN 'Lattafa Perfumes'
    WHEN 'lattafa-angham' THEN 'Lattafa Perfumes'
    WHEN 'maison-baroque-rouge' THEN 'Maison Alhambra'
  END,
  description = CASE id
    WHEN 'lattafa-khamrah' THEN 'Aromë orientale me erëza të ngrohta, fruta të ëmbla dhe bazë vaniljeje. Khamrah u lançua në vitin 2022.'
    WHEN 'lattafa-yara' THEN 'Aromë orientale me vanilje, nota tropikale dhe nuanca të buta pudrore. Yara u lançua në vitin 2020.'
    WHEN 'lattafa-asad' THEN 'Aromë orientale për meshkuj me nota pikante, kafe dhe dru të thatë. Asad u lançua në vitin 2021.'
    WHEN 'lattafa-teriaq' THEN 'Aromë orientale e ëmbël me nota karameleje, mjalti dhe lëkure. Teriaq u lançua në vitin 2024.'
    WHEN 'lattafa-angham' THEN 'Aromë orientale me mandarinë, lavandë, praline dhe kakao. Angham u lançua në vitin 2024.'
    WHEN 'maison-baroque-rouge' THEN 'Aromë orientale me shafran, fruta agrume, lule të bardha dhe dru kashmiri. U lançua në vitin 2021.'
  END,
  details = CASE id
    WHEN 'lattafa-khamrah' THEN jsonb_build_object('Viti i lançimit','2022','Përdorimi','Unisex','Hyrje','Kanellë · arrëmyshk · bergamot','Zemër','Hurma · praline · tuberozë · mahonial','Bazë','Vanilje · tonka · amberwood · mirrë · benzoin · akigalawood')
    WHEN 'lattafa-yara' THEN jsonb_build_object('Viti i lançimit','2020','Përdorimi','Për femra','Hyrje','Orkide · heliotrop · mandarinë','Zemër','Aromë gourmand · fruta tropikale','Bazë','Vanilje · mysk · dru sandali')
    WHEN 'lattafa-asad' THEN jsonb_build_object('Viti i lançimit','2021','Përdorimi','Për meshkuj','Hyrje','Piper i zi · ananas · duhan','Zemër','Patchouli · kafe · iris','Bazë','Vanilje · amber · dru i thatë · benzoin · labdanum')
    WHEN 'lattafa-teriaq' THEN jsonb_build_object('Viti i lançimit','2024','Përdorimi','Unisex','Hyrje','Karamel · bajame e hidhur · piper rozë · kajsi','Zemër','Mjaltë · lule të bardha · raven','Bazë','Vanilje · lëkurë · mysk · labdanum · vetiver')
    WHEN 'lattafa-angham' THEN jsonb_build_object('Viti i lançimit','2024','Përdorimi','Unisex','Hyrje','Xhenxhefil · mandarinë · piper rozë','Zemër','Lavandë · praline · kakao · jasemin','Bazë','Vanilje · amber · mysk')
    WHEN 'maison-baroque-rouge' THEN jsonb_build_object('Viti i lançimit','2021','Përdorimi','Unisex','Hyrje','Shafran · dardhë · mandarinë','Zemër','Jasemin · ylang-ylang · zambak','Bazë','Amber · dru kashmiri · mysk')
  END,
  source_url = CASE id
    WHEN 'lattafa-khamrah' THEN 'https://www.fragrantica.com/perfume/Lattafa-Perfumes/Khamrah-75805.html'
    WHEN 'lattafa-yara' THEN 'https://www.fragrantica.com/perfume/Lattafa-Perfumes/Yara-76880.html'
    WHEN 'lattafa-asad' THEN 'https://www.fragrantica.com/perfume/Lattafa-Perfumes/Asad-72821.html'
    WHEN 'lattafa-teriaq' THEN 'https://www.fragrantica.com/perfume/Lattafa-Perfumes/Teriaq-89850.html'
    WHEN 'lattafa-angham' THEN 'https://www.fragrantica.com/perfume/Lattafa-Perfumes/Angham-96768.html'
    WHEN 'maison-baroque-rouge' THEN 'https://www.fragrantica.com/perfume/Maison-Alhambra/Baroque-Rouge-540-89849.html'
  END
WHERE id IN ('lattafa-khamrah','lattafa-yara','lattafa-asad','lattafa-teriaq','lattafa-angham','maison-baroque-rouge');

INSERT INTO products(id,sku,name,brand_name,description,details,source_url,price_minor,currency,merchant_id,merchant_name,merchant_type,category,image_urls,published)
VALUES
  ('apple-macbook-neo','APL-MAC-NEO','MacBook Neo','Apple','Laptop nga linja MacBook Neo. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €799; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/macbook-neo/',79900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/macbook-neo/b/images/meta/macbook_neo__f2p1f7yafjyy_og.png?202608070402"]'::jsonb,true),
  ('apple-macbook-air','APL-MAC-AIR','MacBook Air','Apple','Laptop nga linja MacBook Air. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €1,449; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/macbook-air/',144900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/macbook-air/z/images/meta/macbook_air_mx__ez5y0k5yy7au_og.png?202610271304"]'::jsonb,true),
  ('apple-macbook-pro','APL-MAC-PRO','MacBook Pro','Apple','Laptop nga linja MacBook Pro. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €2,349; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/macbook-pro/',234900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/macbook-pro/a/images/meta/mbp_splitter__c9bpyxdvy6eu_og.png?202611190203"]'::jsonb,true),
  ('apple-imac','APL-IMAC','iMac','Apple','Kompjuter desktop nga linja iMac. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €1,829; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/imac/',182900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/imac/x/images/meta/imac__kaqcgp2n4duu_og.png?202610271249"]'::jsonb,true),
  ('apple-mac-mini','APL-MAC-MINI','Mac mini','Apple','Kompjuter kompakt nga linja Mac mini. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €1,079; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/mac-mini/',107900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/mac-mini/ab/images/meta/mac-mini__dvce2jrm11w2_og.jpg?202608280404"]'::jsonb,true),
  ('apple-mac-studio','APL-MAC-STUDIO','Mac Studio','Apple','Kompjuter desktop nga linja Mac Studio. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €3,049; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/mac-studio/',304900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/mac-studio/n/images/meta/mac-studio_overview__eedzbosm1t26_og.png?202609250732"]'::jsonb,true),
  ('apple-studio-display','APL-STUDIO-DISPLAY','Studio Display','Apple','Ekran nga linja Studio Display. Çmimi është referencë nga Apple Ireland; oferta lokale nuk është konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €1,699; oferta lokale duhen konfirmuar.'),'https://www.apple.com/ie/studio-display/',169900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/studio-display/f/images/meta/studio-display_overview__cc7vair07fjm_og.png?202606030427"]'::jsonb,true),
  ('apple-studio-display-xdr','APL-STUDIO-DISPLAY-XDR','Studio Display XDR','Apple','Ekran nga linja Studio Display XDR. Çmimi është referencë nga Apple Ireland; oferta lokale nuk është konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €3,499; oferta lokale duhen konfirmuar.'),'https://www.apple.com/ie/studio-display-xdr/',349900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/studio-display-xdr/b/images/meta/studio_display_xdr__dvvwjvcv36uu_og.png?202606030508"]'::jsonb,true),
  ('apple-iphone-duo','APL-IP-DUO','iPhone Duo','Apple','Telefon nga linja iPhone Duo. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €2,369; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/iphone-duo/',236900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/iphone-duo/e/images/meta/iphone-duo_overview__bmsaaq50eyaa_og.png?202611100339"]'::jsonb,true),
  ('apple-iphone-18-pro','APL-IP-18-PRO','iPhone 18 Pro','Apple','Telefon nga linja iPhone 18 Pro. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €1,489; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/iphone-18-pro/',148900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/iphone-18-pro/e/images/meta/iphone-18-pro_overview__bl9no3txkonm_og.png?202611100339"]'::jsonb,true),
  ('apple-iphone-air','APL-IP-AIR','iPhone Air','Apple','Telefon nga linja iPhone Air. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €1,339; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/iphone-air/',133900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/iphone-air/j/images/meta/iphone-air_overview__dwhg6l117yqa_og.png?202611190203"]'::jsonb,true),
  ('apple-iphone-17','APL-IP-17','iPhone 17','Apple','Telefon nga linja iPhone 17. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €1,129; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/iphone-17/',112900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/iphone-17/j/images/meta/iphone-17_overview__cg0rlzmbhl7m_og.png?202611190203"]'::jsonb,true),
  ('apple-iphone-17e','APL-IP-17E','iPhone 17e','Apple','Telefon nga linja iPhone 17e. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €879; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/iphone-17e/',87900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/euro/iphone-17e/a/screens_alt/images/meta/iphone17e_overview__b9tcq8ttub9e_og.png?202611190203"]'::jsonb,true),
  ('apple-iphone-16','APL-IP-16','iPhone 16','Apple','Telefon nga linja iPhone 16. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €1,029; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/shop/goto/buy_iphone/iphone_16',102900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://store.storeimages.cdn-apple.com/1/as-images.apple.com/is/iphone-16-finish-select-202409-6-1inch_GEO_EMEA?wid=1200&hei=630&fmt=jpeg&qlt=95&.v=1724710494350"]'::jsonb,true),
  ('apple-ipad-pro','APL-IPAD-PRO','iPad Pro','Apple','Tablet nga linja iPad Pro. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €1,329; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/ipad-pro/',132900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/ipad-pro/aw/images/meta/ipad-pro_overview__bu4cql27diaa_og.png?202609140244"]'::jsonb,true),
  ('apple-ipad-air','APL-IPAD-AIR','iPad Air','Apple','Tablet nga linja iPad Air. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €839; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/ipad-air/',83900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/ipad-air/ah/images/meta/ipad-air_overview__bc2fd15uec0y_og.png?202611190203"]'::jsonb,true),
  ('apple-ipad','APL-IPAD','iPad','Apple','Tablet nga linja iPad. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €519; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/ipad/',51900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/assets-www/en_WW/ipad/01_og/ipad_family_og_eea730b65.png"]'::jsonb,true),
  ('apple-ipad-mini','APL-IPAD-MINI','iPad mini','Apple','Tablet kompakt nga linja iPad mini. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €769; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/ipad-mini/',76900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/ipad-mini/a/images/meta/ipad_mini__e7xl5m9es5ea_og.png?202610250611"]'::jsonb,true),
  ('apple-watch-series-12','APL-WATCH-12','Apple Watch Series 12','Apple','Orë inteligjente nga linja Apple Watch Series. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €449; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/apple-watch-series-12/',44900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/apple-watch-series-12/a/images/meta/apple-watch-series-12__ep17epp8v16q_og.png?202611190203"]'::jsonb,true),
  ('apple-watch-ultra-4','APL-WATCH-ULTRA-4','Apple Watch Ultra 4','Apple','Orë inteligjente nga linja Apple Watch Ultra. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €899; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/apple-watch-ultra-4/',89900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/apple-watch-ultra-4/a/images/meta/apple-watch-ultra-4__bzmdvy2wwb2a_og.png?202611190203"]'::jsonb,true),
  ('apple-watch-se-3','APL-WATCH-SE-3','Apple Watch SE 3','Apple','Orë inteligjente nga linja Apple Watch SE. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €269; oferta lokale dhe konfigurimi duhen konfirmuar.'),'https://www.apple.com/ie/apple-watch-se-3/',26900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/apple-watch-se-3/c/images/meta/apple-watch-se-3__d0wwc67lzg02_og.png?202609071049"]'::jsonb,true),
  ('apple-airpods-5','APL-AIRPODS-5','AirPods 5','Apple','Kufje nga linja AirPods. Çmimi është referencë nga Apple Ireland; oferta dhe konfigurimi lokal nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Apple Ireland: €149; oferta lokale duhen konfirmuar.'),'https://www.apple.com/ie/airpods-5/',14900,'EUR','shopclass','Pantreg','OWN','Teknologji','["https://www.apple.com/v/airpods-5/a/images/meta/airpods-5__bwo9ith0md42_og.png?202609091444"]'::jsonb,true)
ON CONFLICT (id) DO UPDATE SET
  sku=EXCLUDED.sku,name=EXCLUDED.name,brand_name=EXCLUDED.brand_name,description=EXCLUDED.description,
  details=EXCLUDED.details,source_url=EXCLUDED.source_url,price_minor=EXCLUDED.price_minor,currency=EXCLUDED.currency,
  merchant_id=EXCLUDED.merchant_id,merchant_name=EXCLUDED.merchant_name,merchant_type=EXCLUDED.merchant_type,
  category=EXCLUDED.category,image_urls=EXCLUDED.image_urls,published=EXCLUDED.published,updated_at=now();

INSERT INTO products(id,sku,name,brand_name,description,details,source_url,price_minor,currency,merchant_id,merchant_name,merchant_type,category,image_urls,published)
VALUES
  ('samsung-galaxy-s26-ultra-256','SAM-S26U-256-CV','Galaxy S26 Ultra 256GB','Samsung','Galaxy S26 Ultra me 256 GB hapësirë ruajtjeje, në ngjyrën Cobalt Violet. Çmimi është referencë nga Samsung Ireland; oferta dhe stoku në Kosovë nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Samsung Ireland: €1,259 (30 nëntor 2026). Oferta dhe stoku lokal duhen konfirmuar.'),'https://shop.samsung.com/ie/galaxy-s26-ultra-cobalt-violet-256gb',125900,'EUR','shopclass','Pantreg','OWN','Teknologji > Telefona > Android','["https://shop.samsung.com/ie/images/products/30437/38418/2000x2000/M3PU256.png"]'::jsonb,true),
  ('samsung-galaxy-s26-256','SAM-S26-256-CV','Galaxy S26 256GB','Samsung','Galaxy S26 me 256 GB hapësirë ruajtjeje, në ngjyrën Cobalt Violet. Çmimi është referencë nga Samsung Ireland; oferta dhe stoku në Kosovë nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Samsung Ireland: €1,129 (30 nëntor 2026). Oferta dhe stoku lokal duhen konfirmuar.'),'https://shop.samsung.com/ie/galaxy-s26-cobalt-violet-256gb',112900,'EUR','shopclass','Pantreg','OWN','Teknologji > Telefona > Android','["https://shop.samsung.com/ie/images/products/30413/38370/2000x2000/M1PU256.png"]'::jsonb,true),
  ('samsung-galaxy-buds4-pro','SAM-BUDS4-PRO-BLK','Galaxy Buds4 Pro','Samsung','Kufje Galaxy Buds4 Pro në ngjyrën e zezë. Çmimi është referencë nga Samsung Ireland; oferta dhe stoku në Kosovë nuk janë konfirmuar.',jsonb_build_object('Ngjyra','E zezë','Çmimi referencë','Samsung Ireland: €199 (30 nëntor 2026). Oferta dhe stoku lokal duhen konfirmuar.'),'https://shop.samsung.com/ie/galaxy-buds4-pro-black',19900,'EUR','shopclass','Pantreg','OWN','Teknologji > Audio & video > Kufje','["https://shop.samsung.com/ie/images/products/30457/38459/2000x2000/BACH.BLACK.png"]'::jsonb,true),
  ('lattafa-eclaire','LAT-ECLAIRE','Eclaire','Lattafa Perfumes','Parfum për femra me nota të ëmbla karameleje, qumështi dhe sheqeri, zemër me lule të bardha e mjaltë dhe bazë vaniljeje, praline e mysku.',jsonb_build_object('Përdorimi','Për femra','Hyrje','Karamel · qumësht · sheqer','Zemër','Lule të bardha · mjaltë','Bazë','Vanilje · praline · mysk','Çmimi referencë','Lattafa UAE: AED 148 (~€36.85; kursi AED/EUR 0.248963, 30 nëntor 2026). Çmimi dhe stoku lokal duhen konfirmuar.'),'https://lattafa.com/product/eclaire/',3685,'EUR','lattafa','Lattafa','PARTNER','Bukuri & kujdes > Parfume > Parfume për femra','["https://lattafa.com/wp-content/uploads/2024/05/Eclaire-Bottle-1.jpg"]'::jsonb,true),
  ('lattafa-khamrah-qahwa','LAT-KHAMRAH-QAHWA-100','Khamrah Qahwa','Lattafa Perfumes','Parfum unisex 100 ml, i lançuar në vitin 2023, me erëza të ngrohta, praline e fruta të sheqerosura dhe nota kafeje, vaniljeje e tonka.',jsonb_build_object('Madhësia','100 ml','Viti i lançimit','2023','Përdorimi','Unisex','Hyrje','Xhenxhefil · kanellë · kardamom','Zemër','Praline · fruta të sheqerosura · lule të bardha','Bazë','Kafe · vanilje · tonka · benzoin · mysk','Çmimi referencë','Lattafa UAE: AED 135 (~€33.61; kursi AED/EUR 0.248963, 30 nëntor 2026). Çmimi dhe stoku lokal duhen konfirmuar.'),'https://lattafa.com/product/khamrah-qahwa/',3361,'EUR','lattafa','Lattafa','PARTNER','Bukuri & kujdes > Parfume > Parfume orientale','["https://lattafa.com/wp-content/uploads/2024/05/2-79.jpg"]'::jsonb,true),
  ('lattafa-fakhar-men','LAT-FAKHAR-MEN-100','Fakhar Lattafa Men','Lattafa Perfumes','Parfum për meshkuj 100 ml me nota bergamoti, orrisi e deti, zemër vjollce e amberi dhe bazë myshku lisi e patchouli.',jsonb_build_object('Madhësia','100 ml','Përdorimi','Për meshkuj','Hyrje','Bergamot · orris · nota detare','Zemër','Vjollcë · amber','Bazë','Myshk lisi · patchouli','Çmimi referencë','Lattafa UAE: AED 84 (~€20.91; kursi AED/EUR 0.248963, 30 nëntor 2026). Çmimi dhe stoku lokal duhen konfirmuar.'),'https://lattafa.com/product/fakhar-lattafa-men/',2091,'EUR','lattafa','Lattafa','PARTNER','Bukuri & kujdes > Parfume > Parfume për meshkuj','["https://lattafa.com/wp-content/uploads/2024/06/2-11.jpg"]'::jsonb,true)
ON CONFLICT (id) DO UPDATE SET
  sku=EXCLUDED.sku,name=EXCLUDED.name,brand_name=EXCLUDED.brand_name,description=EXCLUDED.description,
  details=EXCLUDED.details,source_url=EXCLUDED.source_url,price_minor=EXCLUDED.price_minor,currency=EXCLUDED.currency,
  merchant_id=EXCLUDED.merchant_id,merchant_name=EXCLUDED.merchant_name,merchant_type=EXCLUDED.merchant_type,
  category=EXCLUDED.category,image_urls=EXCLUDED.image_urls,published=EXCLUDED.published,updated_at=now();

INSERT INTO products(id,sku,name,brand_name,description,details,source_url,price_minor,currency,merchant_id,merchant_name,merchant_type,category,image_urls,published)
VALUES
  ('samsung-galaxy-s26-ultra-512','SAM-S26U-512-CV','Galaxy S26 Ultra 512GB','Samsung','Galaxy S26 Ultra me 512 GB hapësirë ruajtjeje, në ngjyrën Cobalt Violet. Çmimi është referencë nga Samsung Ireland; oferta dhe stoku në Kosovë nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Samsung Ireland: €1,449 (30 nëntor 2026). Oferta dhe stoku lokal duhen konfirmuar.'),'https://shop.samsung.com/ie/galaxy-s26-ultra-cobalt-violet-512gb',144900,'EUR','shopclass','Pantreg','OWN','Teknologji > Telefona > Android','["https://shop.samsung.com/ie/images/products/30443/38430/2000x2000/M3PU512.png"]'::jsonb,true),
  ('samsung-galaxy-s26-512','SAM-S26-512-CV','Galaxy S26 512GB','Samsung','Galaxy S26 me 512 GB hapësirë ruajtjeje, në ngjyrën Cobalt Violet. Çmimi është referencë nga Samsung Ireland; oferta dhe stoku në Kosovë nuk janë konfirmuar.',jsonb_build_object('Çmimi referencë','Samsung Ireland: €1,339 (30 nëntor 2026). Oferta dhe stoku lokal duhen konfirmuar.'),'https://shop.samsung.com/ie/galaxy-s26-cobalt-violet-512gb',133900,'EUR','shopclass','Pantreg','OWN','Teknologji > Telefona > Android','["https://shop.samsung.com/ie/images/products/30419/38382/2000x2000/M1PU512.png"]'::jsonb,true),
  ('lattafa-ana-abiyedh-rouge','LAT-ANA-ABIYEDH-ROUGE-60','Ana Abiyedh Rouge','Lattafa Perfumes','Parfum woody-spicy 60 ml me dardhë nashi, kumkuat e bergamot në hyrje, karamel e geranium në zemër dhe ambergris, mysk e myshk lisi në bazë.',jsonb_build_object('Madhësia','60 ml','Viti i lançimit','2016','Përdorimi','Unisex','Hyrje','Dardhë nashi · kumkuat · bergamot','Zemër','Karamel · geranium','Bazë','Ambergris · mysk · myshk lisi','Çmimi referencë','Lattafa UAE: AED 76 (~€18.92; kursi AED/EUR 0.248963, 30 nëntor 2026). Çmimi dhe stoku lokal duhen konfirmuar.'),'https://lattafa.com/product/ana-abiyedh-rouge/',1892,'EUR','lattafa','Lattafa','PARTNER','Bukuri & kujdes > Parfume > Parfume orientale','["https://lattafa.com/wp-content/uploads/2024/04/1-63.jpg"]'::jsonb,true),
  ('lattafa-musamam-white-intense','LAT-MUSAMAM-WHITE-INTENSE-100','Musamam White Intense','Lattafa Perfumes','Parfum unisex 100 ml i lançuar në vitin 2023, me bergamot, portokall e erëza, zemër ylang-ylang, kokos e ambroxan dhe bazë dru sandali e benzoin.',jsonb_build_object('Madhësia','100 ml','Viti i lançimit','2023','Përdorimi','Unisex','Hyrje','Bergamot · portokall · erëza','Zemër','Ylang-ylang · kokos · ambroxan','Bazë','Dru sandali · benzoin','Çmimi referencë','Lattafa UAE: AED 165 (~€41.08; kursi AED/EUR 0.248963, 30 nëntor 2026). Çmimi dhe stoku lokal duhen konfirmuar.'),'https://lattafa.com/product/musamam-white-intense/',4108,'EUR','lattafa','Lattafa','PARTNER','Bukuri & kujdes > Parfume > Parfume orientale','["https://lattafa.com/wp-content/uploads/2024/05/Musamam-White-Bottle-1.jpg"]'::jsonb,true),
  ('lattafa-jasoor','LAT-JASOOR-100','Jasoor','Lattafa Perfumes','Parfum 100 ml i etiketuar për meshkuj në faqen e prodhuesit, me bergamot, kardamom, piper e kanellë, zemër livandoje, geranium e duhan dhe bazë tonka, vetiver, lëkurë e patchouli.',jsonb_build_object('Madhësia','100 ml','Viti i lançimit','2023','Përdorimi','Etiketa e prodhuesit: për meshkuj; përshkrimi e përmend si aromë për femra dhe meshkuj.','Hyrje','Bergamot · kardamom · piper · kanellë','Zemër','Livando · geranium · duhan','Bazë','Tonka · vetiver · lëkurë · patchouli','Çmimi referencë','Lattafa UAE: AED 118 (~€29.38; kursi AED/EUR 0.248963, 30 nëntor 2026). Çmimi dhe stoku lokal duhen konfirmuar.'),'https://lattafa.com/product/jasoor/',2938,'EUR','lattafa','Lattafa','PARTNER','Bukuri & kujdes > Parfume > Parfume për meshkuj','["https://lattafa.com/wp-content/uploads/2024/05/2-59.jpg"]'::jsonb,true)
ON CONFLICT (id) DO UPDATE SET
  sku=EXCLUDED.sku,name=EXCLUDED.name,brand_name=EXCLUDED.brand_name,description=EXCLUDED.description,
  details=EXCLUDED.details,source_url=EXCLUDED.source_url,price_minor=EXCLUDED.price_minor,currency=EXCLUDED.currency,
  merchant_id=EXCLUDED.merchant_id,merchant_name=EXCLUDED.merchant_name,merchant_type=EXCLUDED.merchant_type,
  category=EXCLUDED.category,image_urls=EXCLUDED.image_urls,published=EXCLUDED.published,updated_at=now();

INSERT INTO products(id,sku,name,brand_name,description,details,source_url,price_minor,currency,merchant_id,merchant_name,merchant_type,category,image_urls,published)
VALUES
  ('roborock-saros-10r','ROB-SAROS-10R-BLK','Roborock Saros 10R','Roborock','Robot pastrues Roborock Saros 10R, i zi. Çmimi është referencë nga GjirafaMall; oferta dhe stoku i Pantreg nuk janë konfirmuar.',jsonb_build_object('Ngjyra','E zezë','Disponueshmëria te burimi','Me porosi; afati i dorëzimit varet nga furnizimi.','Çmimi referencë','GjirafaMall: €749.50 (30 nëntor 2026; çmim promocional që mund të ndryshojë). Oferta dhe stoku i Pantreg nuk janë konfirmuar.'),'https://gjirafamall.com/robot-pastrues-roborock-saros-10r-i-zi',74950,'EUR','shopclass','Pantreg','OWN','Shtëpi & kuzhinë > Organizim > Pastrimi','["https://mallcdn.gjirafamall.tech/images/74c27e25-e881-4ee5-8b62-58fc3ae2b5cf/74c27e25-e881-4ee5-8b62-58fc3ae2b5cf.webp?width=400&quality=90"]'::jsonb,true),
  ('ambiance-xmas-30-tree-180','AMB-XMAS-30-180','Pemë artificiale Ambiance Xmas 30, 180 cm','Ambiance','Pemë artificiale e Krishtlindjes Ambiance Xmas 30, me lartësi 180 cm. Çmimi është referencë nga GjirafaMall; oferta dhe stoku i Pantreg nuk janë konfirmuar.',jsonb_build_object('Lartësia','180 cm','Disponueshmëria te burimi','Me porosi; afati i dorëzimit varet nga furnizimi.','Çmimi referencë','GjirafaMall: €39.00 (30 nëntor 2026; çmim promocional që mund të ndryshojë). Oferta dhe stoku i Pantreg nuk janë konfirmuar.'),'https://gjirafamall.com/peme-e-artificiale-krishtlindjesh-ambiance-xmas-30-180-cm',3900,'EUR','shopclass','Pantreg','OWN','Shtëpi & kuzhinë > Dekor > Dekor shtëpie','["https://mallcdn.gjirafamall.tech/images/359a20d9-2ae4-4167-aeeb-cfb4bbdfb812/359a20d9-2ae4-4167-aeeb-cfb4bbdfb812.webp?width=400&quality=90"]'::jsonb,true),
  ('icandy-pip-stroller-black','ICANDY-PIP-BLK','iCandy PIP, karrocë kompakte për bebe','iCandy','Karrocë kompakte për bebe, e zezë, me palosje me një dorë. Çmimi është referencë nga GjirafaMall; oferta dhe stoku i Pantreg nuk janë konfirmuar.',jsonb_build_object('Ngjyra','E zezë','Veçori','Palosje me një dorë','Disponueshmëria te burimi','Me porosi; afati i dorëzimit varet nga furnizimi.','Çmimi referencë','GjirafaMall: €399.00 (30 nëntor 2026; çmim promocional që mund të ndryshojë). Oferta dhe stoku i Pantreg nuk janë konfirmuar.'),'https://gjirafamall.com/karroce-bebe-icandy-pip-kompakte-palosje-me-nje-dore-e-zeze',39900,'EUR','shopclass','Pantreg','OWN','Fëmijë & bebe > Bebe > Kujdes për bebe','["https://mallcdn.gjirafamall.tech/images/902182d1-59d9-46a7-a086-dc347251bf21/902182d1-59d9-46a7-a086-dc347251bf21.webp?width=400&quality=90"]'::jsonb,true),
  ('samsung-ue55u8092huxxh','SAM-UE55U8092HUXXH','Samsung UE55U8092HUXXH 55″ 4K UHD TV','Samsung','Televizor Samsung 55 inç me rezolucion 4K UHD dhe panel LED LCD. Çmimi është referencë nga GjirafaMall; oferta dhe stoku i Pantreg nuk janë konfirmuar.',jsonb_build_object('Madhësia e ekranit','55 inç','Rezolucioni','4K UHD','Lloji i ekranit','LED LCD','Disponueshmëria te burimi','Me porosi; afati i dorëzimit varet nga furnizimi.','Çmimi referencë','GjirafaMall: €329.00 (30 nëntor 2026; çmim promocional që mund të ndryshojë). Oferta dhe stoku i Pantreg nuk janë konfirmuar.'),'https://gjirafamall.com/televizor-samsung-ue55u8092huxxh-55-4k-uhd-led-lcd-i-zi',32900,'EUR','shopclass','Pantreg','OWN','Teknologji > Audio & video > Televizorë','["https://mallcdn.gjirafamall.tech/images/18d87a1d-6a57-4ee1-9734-de04bfb9b91f/18d87a1d-6a57-4ee1-9734-de04bfb9b91f.webp?width=400&quality=90"]'::jsonb,true),
  ('ikea-kallax-shelving-white-80275887','IKEA-KALLAX-80275887','KALLAX rafte, të bardha, 77×147 cm','IKEA','Raft KALLAX i bardhë me përmasa 77×147 cm. Çmimi është referencë nga IKEA Ireland; oferta dhe disponueshmëria lokale nuk janë konfirmuar.',jsonb_build_object('Përmasat','77 × 147 cm','Çmimi referencë','IKEA Ireland: €59 (30 nëntor 2026). Oferta dhe disponueshmëria lokale nuk janë konfirmuar.'),'https://www.ikea.com/ie/en/p/kallax-shelving-unit-white-80275887/',5900,'EUR','shopclass','Pantreg','OWN','Shtëpi & kuzhinë > Mobilje > Dhomë ndenjeje','["https://www.ikea.com/ie/en/images/products/kallax-shelving-unit-white__0644757_pe702939_s5.jpg?f=s"]'::jsonb,true),
  ('logitech-mx-master-3s','LOGI-MX-MASTER-3S-GRAPHITE','MX Master 3S Bluetooth Edition','Logitech','Mouse pa tela MX Master 3S Bluetooth Edition, ngjyra Graphite. Çmimi është referencë nga Logitech EU; oferta lokale nuk është konfirmuar.',jsonb_build_object('Ngjyra','Graphite','Disponueshmëria te burimi','Në stok te Logitech EU më 30 nëntor 2026; jo stok lokal.','Çmimi referencë','Logitech EU: €79.99 (30 nëntor 2026; çmim promocional që mund të ndryshojë). Oferta lokale nuk është konfirmuar.'),'https://www.logitech.com/en-eu/shop/p/mx-master-3s.910-006559',7999,'EUR','shopclass','Pantreg','OWN','Teknologji > Aksesorë > Periferikë','["https://resource.logitech.com/content/dam/logitech/en/products/mice/mx-master-3s/mx-master-3s-graphite-ident.jpg"]'::jsonb,true)
ON CONFLICT (id) DO UPDATE SET
  sku=EXCLUDED.sku,name=EXCLUDED.name,brand_name=EXCLUDED.brand_name,description=EXCLUDED.description,
  details=EXCLUDED.details,source_url=EXCLUDED.source_url,price_minor=EXCLUDED.price_minor,currency=EXCLUDED.currency,
  merchant_id=EXCLUDED.merchant_id,merchant_name=EXCLUDED.merchant_name,merchant_type=EXCLUDED.merchant_type,
  category=EXCLUDED.category,image_urls=EXCLUDED.image_urls,published=EXCLUDED.published,updated_at=now();

INSERT INTO products(id,sku,name,brand_name,description,details,source_url,price_minor,currency,merchant_id,merchant_name,merchant_type,category,image_urls,published)
VALUES
  ('ikea-365-food-container-1l','IKEA-365-89269071','IKEA 365+ enë ushqimi me kapak, 1 l','IKEA','Enë drejtkëndore 1 litër nga qelqi rezistent ndaj nxehtësisë, me kapak plastik. E përshtatshme për frigorifer, mikrovalë dhe furrë (pa kapak). Çmimi është referencë nga IKEA Ireland; disponueshmëria lokale nuk është konfirmuar.',jsonb_build_object('Vëllimi','1 l','Materiali','Qelq rezistent ndaj nxehtësisë; kapak polipropileni dhe guarnicion silikoni.','Përdorimi','E sigurt për mikrovalë, furrë pa kapak, ngrirje dhe enëlarëse.','Çmimi referencë','IKEA Ireland: €5.00 (30 nëntor 2026). Disponueshmëria lokale nuk është konfirmuar.'),'https://www.ikea.com/ie/en/p/ikea-365-food-container-with-lid-rectangular-glass-plastic-s89269071/',500,'EUR','shopclass','Pantreg','OWN','Shtëpi & kuzhinë > Kuzhinë > Enë gatimi','["https://www.ikea.com/ie/en/images/products/ikea-365-food-container-with-lid-rectangular-glass-plastic__0594322_pe675641_s5.jpg?f=s"]'::jsonb,true),
  ('braun-air-fryer-43l','BRAUN-AIR-FRYER-43L','Fritezë me ajër Braun, 4.3 l','Braun','Fritezë me ajër Braun me fuqi 1500 W, kapacitet 4.3 litra dhe ngjyrë të zezë. Çmimi është referencë nga Foleja; oferta dhe stoku i Pantreg nuk janë konfirmuar.',jsonb_build_object('Fuqia','1500 W','Kapaciteti','4.3 l','Ngjyra','E zezë','Çmimi referencë','Foleja: €87.00 (30 nëntor 2026; çmim promocional që mund të ndryshojë). Oferta dhe stoku i Pantreg nuk janë konfirmuar.'),'https://www.foleja.com/YLL-200006615/Friteze-me-ajer-Braun-1500W-4.3-L-e-zeze',8700,'EUR','shopclass','Pantreg','OWN','Shtëpi & kuzhinë > Kuzhinë > Pajisje kuzhine','["https://images.foleja.com/media/c3/30/b6/1738249797/friteze-braun-1500w-e-zeze-yll-200006615-0.webp"]'::jsonb,true),
  ('nutribullet-nbf500dg-blender','NUTRIBULLET-NBF500DG','Blender NutriBullet NBF500DG','NutriBullet','Blender NutriBullet NBF500DG me enë 1.6 litra, motor 1200 W dhe përfundim grafit. Çmimi është referencë nga Foleja; oferta dhe stoku i Pantreg nuk janë konfirmuar.',jsonb_build_object('Vëllimi i enës','1.6 l','Fuqia','1200 W','Ngjyra','Grafit','Çmimi referencë','Foleja: €152.10 (30 nëntor 2026; çmim promocional që mund të ndryshojë). Oferta dhe stoku i Pantreg nuk janë konfirmuar.'),'https://www.foleja.com/YLL-200015665/Blender-NutriBullet-NBF500DG-1.6L-1200W-grafit',15210,'EUR','shopclass','Pantreg','OWN','Shtëpi & kuzhinë > Kuzhinë > Pajisje kuzhine','["https://images.foleja.com/media/62/ec/df/1779959060/blender-nutribullet-nbf500dg-16l-1200w-grafit-yll-200015665-0.webp"]'::jsonb,true),
  ('acer-nitro-v17-anv17-61-r3kd','ACER-NITRO-V17-ANV17-61-R3KD','Acer Nitro V 17 ANV17-61-R3KD','Acer','Laptop gaming 17 inç me Ryzen AI 9 365, 32 GB RAM, SSD 1 TB, GeForce RTX 5070 dhe Windows 11 Home. Çmimi është referencë nga Foleja; oferta dhe stoku i Pantreg nuk janë konfirmuar.',jsonb_build_object('Procesori','AMD Ryzen AI 9 365','Memoria','32 GB RAM','Ruajtja','SSD 1 TB','Grafika','NVIDIA GeForce RTX 5070','Ekrani','17 inç','Sistemi operativ','Windows 11 Home','Çmimi referencë','Foleja: €2,560.00 (30 nëntor 2026; çmimi mund të ndryshojë). Oferta dhe stoku i Pantreg nuk janë konfirmuar.'),'https://www.foleja.com/KST-200145436/Laptop-Acer-Nitro-V-17-ANV17-61-R3KD-Ryzen-AI-9-365-32GB-RAM-Memorje-1TB-SSD-GeForce-RTX-5070-17-Windows-11-Home-i-zi',256000,'EUR','shopclass','Pantreg','OWN','Teknologji > Kompjuterë > Laptopë','["https://images.foleja.com/media/18/33/b9/1789048157/acer-nitro-v-17-ai-anv17-61-r3kd-ryz-ai-9-36532gb1tbssdrtx5070w11-home-kst-200145436-0.webp"]'::jsonb,true)
ON CONFLICT (id) DO UPDATE SET
  sku=EXCLUDED.sku,name=EXCLUDED.name,brand_name=EXCLUDED.brand_name,description=EXCLUDED.description,
  details=EXCLUDED.details,source_url=EXCLUDED.source_url,price_minor=EXCLUDED.price_minor,currency=EXCLUDED.currency,
  merchant_id=EXCLUDED.merchant_id,merchant_name=EXCLUDED.merchant_name,merchant_type=EXCLUDED.merchant_type,
  category=EXCLUDED.category,image_urls=EXCLUDED.image_urls,published=EXCLUDED.published,updated_at=now();

UPDATE products
SET category = CASE
  WHEN id='lattafa-eclaire' THEN 'Bukuri & kujdes > Parfume > Parfume për femra'
  WHEN id='lattafa-fakhar-men' THEN 'Bukuri & kujdes > Parfume > Parfume për meshkuj'
  WHEN id='lattafa-jasoor' THEN 'Bukuri & kujdes > Parfume > Parfume për meshkuj'
  WHEN id LIKE 'lattafa-%' OR id='maison-baroque-rouge' THEN 'Bukuri & kujdes > Parfume > Parfume orientale'
  WHEN id LIKE 'apple-macbook-%' THEN 'Teknologji > Kompjuterë > Laptopë'
  WHEN id IN ('apple-imac','apple-mac-mini','apple-mac-studio') THEN 'Teknologji > Kompjuterë > Desktopë'
  WHEN id LIKE 'apple-iphone-%' THEN 'Teknologji > Telefona > iPhone'
  WHEN id LIKE 'apple-ipad%' THEN 'Teknologji > Tableta > iPad'
  WHEN id LIKE 'apple-watch-%' THEN 'Teknologji > Pajisje të veshshme > Ora inteligjente'
  WHEN id LIKE 'apple-studio-display%' THEN 'Teknologji > Monitorë > Monitorë profesionalë'
  WHEN id='apple-airpods-5' THEN 'Teknologji > Audio & video > Kufje'
  ELSE category
END
WHERE id LIKE 'apple-%' OR id LIKE 'lattafa-%' OR id='maison-baroque-rouge';

-- Every ProductPublished event is a full snapshot: consumers (search, pricing)
-- replace their copy of the product with it. Earlier seed batches sent partial
-- payloads, and because all seed events share one timestamp the partial ones
-- were published last and erased brand names, images and tax categories.
CREATE OR REPLACE FUNCTION demo_product_snapshot(p products) RETURNS jsonb
LANGUAGE sql STABLE AS $$
  SELECT jsonb_strip_nulls(jsonb_build_object(
    'productId',p.id,
    'sku',p.sku,
    'name',p.name,
    'brandName',NULLIF(p.brand_name,''),
    'description',NULLIF(p.description,''),
    'details',p.details,
    'sourceUrl',NULLIF(p.source_url,''),
    'category',p.category,
    'imageUrls',p.image_urls,
    'priceMinor',p.price_minor,
    'compareAtPriceMinor',p.compare_at_price_minor,
    'estimatedDeliveryMinBusinessDays',p.estimated_delivery_min_business_days,
    'estimatedDeliveryMaxBusinessDays',p.estimated_delivery_max_business_days,
    'currency',p.currency,
    'merchantId',p.merchant_id,
    'merchantName',p.merchant_name,
    'merchantType',p.merchant_type,
    'taxCategory',p.tax_category
  ))
$$;

INSERT INTO outbox(id,topic,event_key,payload,occurred_at)
SELECT
  'catalog-category-hierarchy-v1-' || p.id,
  'commerce.catalog.v1',
  p.id,
  jsonb_build_object(
    'id','catalog-category-hierarchy-v1-' || p.id,
    'type','commerce.catalog.v1.ProductPublished',
    'version',1,
    'occurredAt',now(),
    'correlationId','catalog-category-hierarchy-v1',
    'key',p.id,
    'data',demo_product_snapshot(p)
  ),
  now()
FROM products p
WHERE p.published AND p.listing_status='PUBLISHED'
ON CONFLICT (id) DO NOTHING;

INSERT INTO outbox(id,topic,event_key,payload,occurred_at)
SELECT
  'seed-' || p.id,
  'commerce.catalog.v1',
  p.id,
  jsonb_build_object(
    'id','seed-' || p.id,
    'type','commerce.catalog.v1.ProductPublished',
    'version',1,
    'occurredAt',now(),
    'correlationId','catalog-seed',
    'key',p.id,
    'data',demo_product_snapshot(p)
  ),
  now()
FROM products p
WHERE p.id IN (
  'lattafa-khamrah',
  'lattafa-yara',
  'lattafa-asad',
  'lattafa-teriaq',
  'lattafa-angham',
  'maison-baroque-rouge'
)
ON CONFLICT (id) DO NOTHING;

INSERT INTO outbox(id,topic,event_key,payload,occurred_at)
SELECT
  'catalog-search-brand-v1-' || p.id,
  'commerce.catalog.v1',
  p.id,
  jsonb_build_object(
    'id','catalog-search-brand-v1-' || p.id,
    'type','commerce.catalog.v1.ProductPublished',
    'version',1,
    'occurredAt',now(),
    'correlationId','catalog-search-brand-v1',
    'key',p.id,
    'data',demo_product_snapshot(p)
  ),
  now()
FROM products p
WHERE p.published AND p.listing_status='PUBLISHED'
ON CONFLICT (id) DO NOTHING;

INSERT INTO outbox(id,topic,event_key,payload,occurred_at)
SELECT
  'search-category-v2-' || p.id,
  'commerce.catalog.v1',
  p.id,
  jsonb_build_object(
    'id','search-category-v2-' || p.id,
    'type','commerce.catalog.v1.ProductPublished',
    'version',1,
    'occurredAt',now(),
    'correlationId','catalog-search-category-v2',
    'key',p.id,
    'data',demo_product_snapshot(p)
  ),
  now()
FROM products p
WHERE p.published AND p.listing_status='PUBLISHED'
ON CONFLICT (id) DO NOTHING;

INSERT INTO outbox(id,topic,event_key,payload,occurred_at)
SELECT
  'catalog-richdata-v1-' || p.id,
  'commerce.catalog.v1',
  p.id,
  jsonb_build_object(
    'id','catalog-richdata-v1-' || p.id,
    'type','commerce.catalog.v1.ProductPublished',
    'version',1,
    'occurredAt',now(),
    'correlationId','catalog-richdata-v1',
    'key',p.id,
    'data',demo_product_snapshot(p)
  ),
  now()
FROM products p
WHERE p.published AND p.listing_status='PUBLISHED'
ON CONFLICT (id) DO NOTHING;

INSERT INTO outbox(id,topic,event_key,payload,occurred_at)
SELECT
  'catalog-currency-eur-v1-' || p.id,
  'commerce.catalog.v1',
  p.id,
  jsonb_build_object(
    'id','catalog-currency-eur-v1-' || p.id,
    'type','commerce.catalog.v1.ProductPublished',
    'version',1,
    'occurredAt',now(),
    'correlationId','catalog-currency-eur-v1',
    'key',p.id,
    'data',demo_product_snapshot(p)
  ),
  now()
FROM products p
WHERE p.published AND p.listing_status='PUBLISHED'
ON CONFLICT (id) DO NOTHING;

-- Re-publish full snapshots once so stacks seeded before the fix above get
-- their brand names, images and tax categories back in search and pricing.
INSERT INTO outbox(id,topic,event_key,payload,occurred_at)
SELECT
  'catalog-snapshot-v3-' || p.id,
  'commerce.catalog.v1',
  p.id,
  jsonb_build_object(
    'id','catalog-snapshot-v3-' || p.id,
    'type','commerce.catalog.v1.ProductPublished',
    'version',1,
    'occurredAt',now(),
    'correlationId','catalog-snapshot-v3',
    'key',p.id,
    'data',demo_product_snapshot(p)
  ),
  now() + interval '1 second'
FROM products p
WHERE p.published AND p.listing_status='PUBLISHED'
ON CONFLICT (id) DO NOTHING;

-- Every published product once more, under an event ID that carries a hash of
-- its snapshot. Consumers apply each event ID only once, so the fixed IDs above
-- reach them a single time: a product whose seed data later changed (a renamed
-- shop, a new price) kept its old copy in search and pricing. With the hash, an
-- unchanged product is not sent again and a changed one is sent exactly once.
-- One second after the block above, so it is relayed last.
INSERT INTO outbox(id,topic,event_key,payload,occurred_at)
SELECT
  'catalog-seed-snapshot-' || p.id || '-' || md5(demo_product_snapshot(p)::text),
  'commerce.catalog.v1',
  p.id,
  jsonb_build_object(
    'id','catalog-seed-snapshot-' || p.id || '-' || md5(demo_product_snapshot(p)::text),
    'type','commerce.catalog.v1.ProductPublished',
    'version',1,
    'occurredAt',now(),
    'correlationId','catalog-seed-snapshot',
    'key',p.id,
    'data',demo_product_snapshot(p)
  ),
  now() + interval '2 seconds'
FROM products p
WHERE p.published AND p.listing_status='PUBLISHED'
ON CONFLICT (id) DO NOTHING;
