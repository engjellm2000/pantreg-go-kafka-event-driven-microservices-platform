"use client";

import { StockControl } from "./stock-control";
import { SellerEarnings, SellerShipments } from "./seller-orders";
import { SellerStatistics } from "./seller-statistics";
import Link from "next/link";
import { FormEvent, useCallback, useEffect, useState } from "react";
import type { StoreProduct } from "../cart-provider";
import { sellerTerms } from "../business";
import { formatPrice } from "../format-price";
import MerchantAvatar from "../merchant-avatar";
import ProductArtwork from "../product-artwork";
import { safeProductImageUrls } from "../product-images";
import ListingPhotos from "./listing-photos";
import { categorySegments, leafCategoryOptions } from "../category-tree";
import styles from "./page.module.css";
import payoutStyles from "./seller-payouts.module.css";

const sellerCategoryOptions = leafCategoryOptions();

type Seller = {
  id: string;
  legalName: string;
  storeName: string;
  status: "PENDING" | "APPROVED" | "SUSPENDED";
  profileImageUrl?: string;
  termsVersion?: string;
  termsAcceptedAt?: string | null;
};

type SellerListing = StoreProduct & {
  sku: string;
  published: boolean;
  listingStatus: "DRAFT" | "PENDING_REVIEW" | "PUBLISHED" | "REJECTED" | "SUSPENDED";
};

function parsePriceMinor(value: string) {
  const normalized = value.trim().replace(",", ".");
  if (!/^\d+(?:\.\d{1,2})?$/.test(normalized)) return null;
  const [whole, fraction = ""] = normalized.split(".");
  const priceMinor = Number(whole) * 100 + Number(fraction.padEnd(2, "0"));
  return Number.isSafeInteger(priceMinor) ? priceMinor : null;
}

function isValidProfileImageUrl(value: string) {
  if (!value) return true;
  if (value.length > 2048) return false;
  try {
    const url = new URL(value);
    return url.protocol === "https:" && Boolean(url.hostname) && !url.username && !url.password;
  } catch {
    return false;
  }
}

function parseImageUrls(value: string) {
  const entries = value.split(/\r?\n/).map((line) => line.trim()).filter(Boolean);
  if (entries.length > 12) throw new Error("Mund të shtosh deri në 12 fotografi.");

  const urls = new Set<string>();
  for (const entry of entries) {
    // Photos uploaded here are served from our own /media address.
    if (entry.startsWith("/media/") && safeProductImageUrls([entry]).length === 1) {
      urls.add(entry);
      continue;
    }
    try {
      const url = new URL(entry);
      if (entry.length > 2048 || url.protocol !== "https:" || !url.hostname || url.username || url.password) {
        throw new Error();
      }
    } catch {
      throw new Error("Çdo fotografi duhet të ketë adresë të vlefshme HTTPS.");
    }
    urls.add(entry);
  }
  return [...urls];
}

function listingStatusLabel(status: SellerListing["listingStatus"]) {
  switch (status) {
    case "DRAFT": return "Draft";
    case "PENDING_REVIEW": return "Në shqyrtim";
    case "PUBLISHED": return "Publikuar";
    case "REJECTED": return "Kërkon ndryshime";
    case "SUSPENDED": return "I pezulluar";
  }
}

export default function SellerPage() {
  const [user, setUser] = useState<{ id: string; displayName: string } | null>(null);
  const [seller, setSeller] = useState<Seller | null>(null);
  const [listings, setListings] = useState<SellerListing[]>([]);
  const [listingsCursor, setListingsCursor] = useState("");
  const [listingsHaveMore, setListingsHaveMore] = useState(false);
  const [listingsLoading, setListingsLoading] = useState(false);
  const [listingsError, setListingsError] = useState("");
  const [loading, setLoading] = useState(true);
  const [submitting, setSubmitting] = useState(false);
  const [profileSubmitting, setProfileSubmitting] = useState(false);
  const [profileImageUrl, setProfileImageUrl] = useState("");
  const [profileNotice, setProfileNotice] = useState("");
  const [listingSubmitting, setListingSubmitting] = useState(false);
  const [submittingReviewId, setSubmittingReviewId] = useState("");
  const [editingListing, setEditingListing] = useState<SellerListing | null>(null);
  const [imageDraft, setImageDraft] = useState("");
  // Photo descriptions (alt text) by photo address, so reordering and
  // removing photos keeps each description with its photo.
  const [altDraft, setAltDraft] = useState<Record<string, string>>({});
  const [listingNotice, setListingNotice] = useState("");
  const [error, setError] = useState("");
  const [acceptingTerms, setAcceptingTerms] = useState(false);
  const [termsError, setTermsError] = useState("");
  const imageDraftEntries = imageDraft.split(/\r?\n/).map((line) => line.trim()).filter(Boolean);

  const loadListings = useCallback(async (cursor = "", append = false) => {
    setListingsLoading(true);
    setListingsError("");
    try {
      const parameters = new URLSearchParams({ limit: "50" });
      if (cursor) parameters.set("cursor", cursor);
      const response = await fetch(`/api/seller/products?${parameters.toString()}`, { cache: "no-store" });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error ?? "Nuk u ngarkuan listimet.");
      if (!Array.isArray(body)) throw new Error("Përgjigjja e listimeve nuk është e vlefshme.");
      const nextCursor = response.headers.get("x-next-cursor") ?? "";
      setListings((current) => append ? [...current, ...body] : body);
      setListingsCursor(nextCursor);
      setListingsHaveMore(response.headers.get("x-has-more") === "true" && nextCursor !== "");
    } catch (cause) {
      setListingsError(cause instanceof Error ? cause.message : "Nuk u ngarkuan listimet.");
    } finally {
      setListingsLoading(false);
    }
  }, []);

  useEffect(() => {
    async function load() {
      try {
        const auth = await fetch("/api/auth/me", { cache: "no-store" });
        if (!auth.ok) {
          setUser(null);
          setLoading(false);
          return;
        }
        setUser(await auth.json());
        const response = await fetch("/api/seller/dashboard", { cache: "no-store" });
        if (response.ok) {
          const currentSeller: Seller = await response.json();
          setSeller(currentSeller);
          setProfileImageUrl(currentSeller.profileImageUrl ?? "");
          if (currentSeller.status === "APPROVED") await loadListings();
        }
      } catch {
        setError("Nuk u arrit të ngarkohet statusi i dyqanit.");
      } finally {
        setLoading(false);
      }
    }
    load();
  }, [loadListings]);

  async function apply(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSubmitting(true);
    setError("");
    const form = new FormData(event.currentTarget);
    const photoUrl = String(form.get("profileImageUrl") ?? "").trim();
    if (!isValidProfileImageUrl(photoUrl)) {
      setError("Fotografia duhet të ketë adresë publike HTTPS.");
      setSubmitting(false);
      return;
    }
    try {
      const response = await fetch("/api/seller/applications", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({
          legalName: String(form.get("legalName") ?? ""),
          storeName: String(form.get("storeName") ?? ""),
          taxNumber: String(form.get("taxNumber") ?? ""),
          businessAddress: String(form.get("businessAddress") ?? ""),
          contactEmail: String(form.get("contactEmail") ?? ""),
          profileImageUrl: photoUrl,
          termsVersion: sellerTerms.version,
        }),
      });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error ?? "Aplikimi nuk u krye.");
      setSeller(body);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Aplikimi nuk u krye.");
    } finally {
      setSubmitting(false);
    }
  }

  async function acceptTerms() {
    setAcceptingTerms(true);
    setTermsError("");
    try {
      const response = await fetch("/api/seller/terms", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ version: sellerTerms.version }),
      });
      const body = await response.json().catch(() => ({}));
      if (!response.ok) {
        setTermsError(response.status === 403
          ? "Vetëm pronari i dyqanit mund t'i pranojë kushtet."
          : "Pranimi nuk u ruajt. Provo përsëri.");
        return;
      }
      setSeller((current) => current && { ...current, ...(body as Pick<Seller, "termsVersion" | "termsAcceptedAt">) });
    } catch {
      setTermsError("Pranimi nuk u ruajt. Kontrollo lidhjen dhe provo përsëri.");
    } finally {
      setAcceptingTerms(false);
    }
  }

  async function saveProfile(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setProfileSubmitting(true);
    setError("");
    setProfileNotice("");
    const value = profileImageUrl.trim();
    if (!isValidProfileImageUrl(value)) {
      setError("Fotografia duhet të ketë adresë publike HTTPS.");
      setProfileSubmitting(false);
      return;
    }
    try {
      const response = await fetch("/api/seller/profile", {
        method: "PUT",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ profileImageUrl: value }),
      });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error ?? "Fotografia nuk u ruajt.");
      setSeller(body);
      setProfileImageUrl(body.profileImageUrl ?? "");
      setProfileNotice("Fotografia e profilit u ruajt.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Fotografia nuk u ruajt.");
    } finally {
      setProfileSubmitting(false);
    }
  }

  async function saveListing(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setListingSubmitting(true);
    setListingsError("");
    setListingNotice("");
    const form = new FormData(event.currentTarget);
    const priceMinor = parsePriceMinor(String(form.get("price") ?? ""));
    if (priceMinor === null) {
      setListingsError("Shkruaj një çmim të vlefshëm në euro, me deri në dy shifra dhjetore.");
      setListingSubmitting(false);
      return;
    }
    const compareAtPriceValue = String(form.get("compareAtPrice") ?? "").trim();
    const compareAtPriceMinor = compareAtPriceValue ? parsePriceMinor(compareAtPriceValue) : null;
    if (compareAtPriceValue && compareAtPriceMinor === null) {
      setListingsError("Shkruaj një çmim të vlefshëm para ofertës.");
      setListingSubmitting(false);
      return;
    }
    if (compareAtPriceMinor !== null && compareAtPriceMinor <= priceMinor) {
      setListingsError("Çmimi para ofertës duhet të jetë më i lartë se çmimi aktual.");
      setListingSubmitting(false);
      return;
    }
    const minDeliveryValue = String(form.get("estimatedDeliveryMinBusinessDays") ?? "").trim();
    const maxDeliveryValue = String(form.get("estimatedDeliveryMaxBusinessDays") ?? "").trim();
    const minDeliveryDays = minDeliveryValue ? Number(minDeliveryValue) : null;
    const maxDeliveryDays = maxDeliveryValue ? Number(maxDeliveryValue) : null;
    if (Boolean(minDeliveryValue) !== Boolean(maxDeliveryValue) ||
      (minDeliveryDays !== null && (!Number.isInteger(minDeliveryDays) || minDeliveryDays < 1 || minDeliveryDays > 60)) ||
      (maxDeliveryDays !== null && (!Number.isInteger(maxDeliveryDays) || maxDeliveryDays < 1 || maxDeliveryDays > 60)) ||
      (minDeliveryDays !== null && maxDeliveryDays !== null && minDeliveryDays > maxDeliveryDays)) {
      setListingsError("Shkruaj të dyja vlerat e afatit si ditë pune të plota, nga 1 deri në 60; minimumi nuk mund të kalojë maksimumin.");
      setListingSubmitting(false);
      return;
    }

    let imageUrls: string[];
    try {
      imageUrls = parseImageUrls(String(form.get("imageUrls") ?? ""));
    } catch (cause) {
      setListingsError(cause instanceof Error ? cause.message : "Kontrollo adresat e fotografive.");
      setListingSubmitting(false);
      return;
    }

    const body = {
      sku: String(form.get("sku") ?? "").trim(),
      name: String(form.get("name") ?? "").trim(),
      brandName: String(form.get("brandName") ?? "").trim(),
      description: String(form.get("description") ?? "").trim(),
      priceMinor,
      compareAtPriceMinor,
      estimatedDeliveryMinBusinessDays: minDeliveryDays,
      estimatedDeliveryMaxBusinessDays: maxDeliveryDays,
      currency: "EUR",
      category: String(form.get("category") ?? "").trim(),
      imageUrls,
      imageAlts: imageUrls.map((url) => altDraft[url]?.trim() ?? ""),
    };

    try {
      const response = await fetch(
        editingListing ? `/api/seller/products/${encodeURIComponent(editingListing.id)}` : "/api/seller/products",
        {
          method: editingListing ? "PUT" : "POST",
          headers: { "content-type": "application/json" },
          body: JSON.stringify(body),
        },
      );
      const result = await response.json();
      if (!response.ok) throw new Error(result.error ?? "Listimi nuk u ruajt.");
      setEditingListing(null);
      setImageDraft("");
      setAltDraft({});
      setListingNotice(editingListing
        ? "Ndryshimet u ruajtën dhe listimi u dërgua për shqyrtim."
        : "Listimi u ruajt si draft. Dërgoje për shqyrtim kur të jetë gati.");
      await loadListings();
    } catch (cause) {
      setListingsError(cause instanceof Error ? cause.message : "Listimi nuk u ruajt.");
    } finally {
      setListingSubmitting(false);
    }
  }

  async function submitForReview(listing: SellerListing) {
    setSubmittingReviewId(listing.id);
    setListingsError("");
    setListingNotice("");
    try {
      const response = await fetch(`/api/seller/products/${encodeURIComponent(listing.id)}/submit`, { method: "POST" });
      const result = await response.json();
      if (!response.ok) throw new Error(result.error ?? "Listimi nuk u dërgua për shqyrtim.");
      setListingNotice("Listimi u dërgua për shqyrtim.");
      await loadListings();
    } catch (cause) {
      setListingsError(cause instanceof Error ? cause.message : "Listimi nuk u dërgua për shqyrtim.");
    } finally {
      setSubmittingReviewId("");
    }
  }

  if (loading) return <main className="auth-page"><section className="account-loading">Po ngarkojmë…</section></main>;
  if (!user) return <main className="auth-page"><section className="auth-card account-gate"><h1>Hyr për t’u bërë shitës</h1><p className="auth-lead">Procesi për bizneset nis me një llogari Pantreg, pastaj plotëson të dhënat e dyqanit dhe dërgon aplikimin për verifikim.</p><Link className="button auth-submit" href="/login?next=%2Fseller&amp;register=1">Krijo llogari për biznesin</Link><p className="auth-switch">Ke llogari? <Link href="/login?next=%2Fseller">Hyr dhe vazhdo aplikimin</Link></p></section></main>;

  return <main className="seller-page">
    <section className="seller-shell">
      {seller ? <article className="seller-status-card">
        <p className={styles.eyebrow}>Paneli i shitësit</p>
        <div className={styles.storeRow}>
          <span className={styles.avatar}><MerchantAvatar name={seller.storeName} imageUrl={seller.profileImageUrl} /></span>
          <h1 className={styles.storeName}>{seller.storeName}</h1>
          <div className={`seller-status ${seller.status.toLowerCase()}`}>{seller.status === "APPROVED" ? "I miratuar" : seller.status === "SUSPENDED" ? "I pezulluar" : "Në shqyrtim"}</div>
        </div>
        <dl>
          <div><dt>Emri ligjor</dt><dd>{seller.legalName}</dd></div>
          <div><dt>ID e dyqanit</dt><dd>{seller.id}</dd></div>
        </dl>
        {seller.status === "PENDING" && <p className="seller-note">Aplikimi është dërguar te ekipi i Pantreg. Do të njoftohesh pasi të përfundojë verifikimi.</p>}
        {seller.status === "APPROVED" && !seller.termsAcceptedAt && <section className={payoutStyles.terms} aria-labelledby="seller-terms-title">
          <p id="seller-terms-title"><strong>Prano kushtet për shitësit.</strong> Deri atëherë nuk mund të dërgosh produkte të reja për shqyrtim.</p>
          <p>Komisioni {sellerTerms.commissionPercent}% i çdo shitjeje; fitimet lirohen për pagesë pas {sellerTerms.payoutHoldDays} ditësh. <Link href="/kushtet-per-shitesit">Lexo kushtet</Link></p>
          <button className="button" type="button" disabled={acceptingTerms} onClick={() => void acceptTerms()}>
            {acceptingTerms ? "Po ruhet…" : "Pranoj kushtet"}
          </button>
          {termsError && <p className="form-error" role="alert">{termsError}</p>}
        </section>}
        <form className="seller-profile-form" onSubmit={saveProfile} aria-busy={profileSubmitting}>
          <label htmlFor="seller-profile-image">Fotografia e profilit</label>
          <div className="seller-profile-image-edit">
            <span className={styles.avatarSmall}><MerchantAvatar name={seller.storeName} imageUrl={profileImageUrl} decorative /></span>
            <div>
              <input
                id="seller-profile-image"
                name="profileImageUrl"
                type="url"
                inputMode="url"
                autoComplete="url"
                placeholder="https://..."
                value={profileImageUrl}
                onChange={(event) => setProfileImageUrl(event.currentTarget.value)}
                disabled={profileSubmitting}
              />
              <small>Ngjit adresën publike HTTPS të fotografisë së dyqanit.</small>
            </div>
            <button className="button button-secondary" type="submit" disabled={profileSubmitting}>
              {profileSubmitting ? "Po ruhet…" : "Ruaj fotografinë"}
            </button>
          </div>
          {profileNotice && <p className="seller-submit-status" role="status">{profileNotice}</p>}
          {error && <p className="form-error" role="alert">{error}</p>}
        </form>
      </article> : <article className="seller-application">
        <h1>Apliko si shitës</h1>
        <p>Regjistrimi për bizneset kërkon të dhënat ligjore të kompanisë. Aplikimet verifikohen para se dyqani të publikohet.</p>
        <form onSubmit={apply} aria-busy={submitting}>
          <fieldset disabled={submitting}>
            <label>Emri ligjor i biznesit<input name="legalName" required maxLength={160} autoComplete="organization" /></label>
            <label>Emri i dyqanit në Pantreg<input name="storeName" required maxLength={80} /></label>
            <label>Numri fiskal / NUI<input name="taxNumber" required maxLength={40} /></label>
            <label>Adresa e biznesit<input name="businessAddress" required maxLength={300} autoComplete="street-address" /></label>
            <label>Emaili për porositë<input name="contactEmail" type="email" required maxLength={254} autoComplete="email" /></label>
            <label>Fotografia e profilit <span>(opsionale)</span><input name="profileImageUrl" type="url" inputMode="url" placeholder="https://..." /></label>
            <small className="seller-profile-help">Përdor një adresë publike HTTPS; fotografinë mund ta ndryshosh nga profili i dyqanit.</small>
            <label className={payoutStyles.termsCheck}>
              <input name="acceptTerms" type="checkbox" required />
              <span>
                Pranoj <Link href="/kushtet-per-shitesit" target="_blank">Kushtet për shitësit</Link>: komision {sellerTerms.commissionPercent}% i çdo shitjeje dhe pagesë e fitimeve pas {sellerTerms.payoutHoldDays} ditësh.
              </span>
            </label>
          </fieldset>
          {error && <p className="form-error" role="alert">{error}</p>}
          {submitting && <p className="seller-submit-status" role="status">Mos mbyll faqen derisa aplikimi të ruhet.</p>}
          <button className="button" type="submit" disabled={submitting}>{submitting ? "Po dërgohet…" : "Dërgo aplikimin"}</button>
        </form>
      </article>}
      {seller?.status === "APPROVED" && <SellerShipments />}
      {seller?.status === "APPROVED" && <SellerEarnings />}
      {seller?.status === "APPROVED" && <SellerStatistics />}
      {seller?.status === "APPROVED" && <section className="seller-management" aria-labelledby="seller-listings-heading">
        <div className="seller-listings-heading">
          <div>
            <h2 id="seller-listings-heading">Listimet e dyqanit</h2>
            <p>Krijo produkte, shto fotografi dhe ndiq statusin e shqyrtimit.</p>
          </div>
          <button className="button seller-refresh" type="button" onClick={() => loadListings()} disabled={listingsLoading}>
            {listingsLoading ? "Po rifreskohet…" : "Rifresko"}
          </button>
        </div>
        {listingNotice && <p className="seller-submit-status" role="status">{listingNotice}</p>}
        {listingsError && <p className="form-error" role="alert">{listingsError}</p>}
        {listingsLoading && listings.length === 0 ? <p className="seller-listings-empty" role="status">Po ngarkohen listimet…</p> :
          listingsError && listings.length === 0 ? null :
            listings.length === 0 ? <p className="seller-listings-empty">Ende nuk ke listime. Krijo produktin e parë nga formulari.</p> :
            <ul className="seller-listings">
              {listings.map((listing) => <li className="seller-listing" key={listing.id}>
                <div className="seller-listing-art">
                  <ProductArtwork product={{ ...listing, imageUrls: safeProductImageUrls(listing.imageUrls) }} />
                </div>
                <div className="seller-listing-details">
                  <span className={`seller-listing-state ${listing.listingStatus.toLowerCase()}`}>{listingStatusLabel(listing.listingStatus)}</span>
                  <h3>{listing.name}</h3>
                  {listing.brandName && <p>Marka {listing.brandName}</p>}
                  <p>{listing.category} · SKU {listing.sku}</p>
                  <strong>{formatPrice(listing.priceMinor, listing.currency)}</strong>
                  {listing.compareAtPriceMinor && listing.compareAtPriceMinor > listing.priceMinor &&
                    <small>Para ofertës: <del>{formatPrice(listing.compareAtPriceMinor, listing.currency)}</del></small>}
                  {listing.estimatedDeliveryMinBusinessDays && listing.estimatedDeliveryMaxBusinessDays &&
                    <small>Afati i propozuar: {listing.estimatedDeliveryMinBusinessDays}–{listing.estimatedDeliveryMaxBusinessDays} ditë pune</small>}
                </div>
                <div className="seller-listing-actions">
                  {listing.listingStatus !== "SUSPENDED" && listing.listingStatus !== "PENDING_REVIEW" &&
                    <button className="button button-secondary" type="button" onClick={() => {
                      setEditingListing(listing);
                      setImageDraft(listing.imageUrls?.join("\n") ?? "");
                      setAltDraft(Object.fromEntries((listing.imageUrls ?? []).map((url, index) => [url, listing.imageAlts?.[index] ?? ""])));
                    }}>Ndrysho</button>}
                  {(listing.listingStatus === "DRAFT" || listing.listingStatus === "REJECTED") &&
                    <button className="button" type="button" onClick={() => submitForReview(listing)} disabled={submittingReviewId === listing.id}>
                      {submittingReviewId === listing.id ? "Po dërgohet…" : "Dërgo për shqyrtim"}
                    </button>}
                  {listing.listingStatus !== "SUSPENDED" && <StockControl listingId={listing.id} />}
                </div>
              </li>)}
            </ul>}
        {listingsHaveMore && <div className="seller-more-listings">
          <button className="button button-secondary" type="button" onClick={() => loadListings(listingsCursor, true)} disabled={listingsLoading}>
            {listingsLoading ? "Po ngarkohen…" : "Shfaq më shumë"}
          </button>
        </div>}
        {seller.status === "APPROVED" && <div className="seller-listing-form">
          <h3>{editingListing ? "Ndrysho listimin" : "Shto produkt"}</h3>
          <p>Ngarko fotografitë nga pajisja ose ngjit adresën HTTPS të një fotografie.</p>
          <form key={editingListing?.id ?? "new-listing"} onSubmit={saveListing} aria-busy={listingSubmitting}>
            <fieldset disabled={listingSubmitting}>
              <label>Emri i produktit<input name="name" required maxLength={160} defaultValue={editingListing?.name ?? ""} /></label>
              <div className="seller-form-row">
                <label>Marka<input name="brandName" maxLength={120} defaultValue={editingListing?.brandName ?? ""} /></label>
                <label>Kategoria
                  <select name="category" required defaultValue={editingListing?.category ?? ""}>
                    <option value="" disabled>Zgjidh kategorinë</option>
                    {editingListing?.category && !sellerCategoryOptions.some((option) => option.path === editingListing.category) && (
                      <option value={editingListing.category}>
                        {categorySegments(editingListing.category).join(" / ")} (kategoria ekzistuese)
                      </option>
                    )}
                    {sellerCategoryOptions.map((option) => (
                      <option key={option.path} value={option.path}>
                        {categorySegments(option.path).join(" / ")}
                      </option>
                    ))}
                  </select>
                </label>
              </div>
              <div className="seller-form-row">
                <label>SKU<input name="sku" required maxLength={120} defaultValue={editingListing?.sku ?? ""} /></label>
                <label>Çmimi (€)<input name="price" type="text" inputMode="decimal" required defaultValue={editingListing ? (editingListing.priceMinor / 100).toFixed(2) : ""} /></label>
              </div>
              <label>Çmimi para ofertës (€), opsional<input name="compareAtPrice" type="text" inputMode="decimal" defaultValue={editingListing?.compareAtPriceMinor ? (editingListing.compareAtPriceMinor / 100).toFixed(2) : ""} aria-describedby="seller-offer-help" /></label>
              <span className="seller-field-help" id="seller-offer-help">Shfaqet si çmim i mëparshëm vetëm kur është më i lartë se çmimi aktual.</span>
              <div className="seller-form-row">
                <label>Afati minimal i dërgesës (ditë pune)<input name="estimatedDeliveryMinBusinessDays" type="number" min="1" max="60" step="1" inputMode="numeric" defaultValue={editingListing?.estimatedDeliveryMinBusinessDays ?? ""} aria-describedby="seller-delivery-help" /></label>
                <label>Afati maksimal i dërgesës (ditë pune)<input name="estimatedDeliveryMaxBusinessDays" type="number" min="1" max="60" step="1" inputMode="numeric" defaultValue={editingListing?.estimatedDeliveryMaxBusinessDays ?? ""} aria-describedby="seller-delivery-help" /></label>
              </div>
              <span className="seller-field-help" id="seller-delivery-help">Opsionale; plotëso të dyja fushat. Afati shqyrtohet para publikimit dhe shfaqet si vlerësim, jo si garanci.</span>
              <label>Përshkrimi<textarea name="description" rows={3} maxLength={2000} defaultValue={editingListing?.description ?? ""} /></label>
              <input type="hidden" name="imageUrls" value={imageDraft} />
              <ListingPhotos photos={imageDraftEntries} disabled={listingSubmitting}
                onChange={(photos) => setImageDraft(photos.join("\n"))}
                alts={altDraft} onAltChange={(photo, alt) => setAltDraft((current) => ({ ...current, [photo]: alt }))} />
            </fieldset>
            <div className="seller-listing-form-actions">
              <button className="button" type="submit" disabled={listingSubmitting}>{listingSubmitting ? "Po ruhet…" : editingListing ? "Ruaj dhe dërgo për shqyrtim" : "Krijo draft"}</button>
              {editingListing && <button className="button button-secondary" type="button" onClick={() => {
                setEditingListing(null);
                setImageDraft("");
                setAltDraft({});
              }} disabled={listingSubmitting}>Anulo</button>}
            </div>
          </form>
        </div>}
      </section>}
    </section>
  </main>;
}
