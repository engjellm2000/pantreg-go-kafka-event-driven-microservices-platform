"use client";

import { cn } from "@/lib/cn";
import Link from "next/link";
import { FormEvent, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { formatPrice } from "../format-price";
import { useFavorites } from "../favorites-provider";
import FavoriteButton from "../favorite-button";
import ProductArtwork from "../product-artwork";
import CartButton from "../cart-button";
import ProductIdentity from "../product-identity";
import ProductPrice from "../product-price";
import type { StoreProduct } from "../cart-provider";
import { SecurityPanel } from "./security-panel";
import { OrderLineThumbnail, orderDate, type AccountOrder } from "../order-lines";
import BuyAgainButton from "../buy-again";
import { returnReasonLabel, returnStatusLabel, type ReturnRequest } from "../return-requests";
import {
  BellRing, ChevronRight, FileText, Heart, KeyRound, LifeBuoy, Mail, MapPin, Package, RotateCcw, ShieldCheck, Star, Store, UserRound,
  type IconComponent,
} from "@/components/icons";
import MyCouponsBanner from "../my-coupons";
import { business } from "../business";
import styles from "./page.module.css";

type Tab = "profile" | "orders" | "saved" | "reviews" | "stock-alerts" | "emails" | "invoices" | "returns" | "addresses" | "password" | "security" | "support";
const tabs: { id: Tab; label: string; icon: IconComponent }[] = [
  { id: "profile", label: "Të dhënat personale", icon: UserRound },
  { id: "orders", label: "Porositë", icon: Package },
  { id: "saved", label: "Lista e dëshirave", icon: Heart },
  { id: "reviews", label: "Vlerësimet", icon: Star },
  { id: "stock-alerts", label: "Njoftimet e stokut", icon: BellRing },
  { id: "emails", label: "Emailat me oferta", icon: Mail },
  { id: "invoices", label: "Faturat", icon: FileText },
  { id: "returns", label: "Kthime & rimbursime", icon: RotateCcw },
  { id: "addresses", label: "Adresat", icon: MapPin },
  { id: "password", label: "Ndrysho fjalëkalimin", icon: KeyRound },
  { id: "security", label: "Siguria dhe privatësia", icon: ShieldCheck },
  { id: "support", label: "Ndihmë", icon: LifeBuoy },
];

const tabHashes: Record<Tab, string> = {
  profile: "te-dhenat",
  orders: "porosite",
  saved: "te-ruajtura",
  reviews: "vleresimet",
  "stock-alerts": "njoftimet-e-stokut",
  emails: "emailat",
  invoices: "faturat",
  returns: "kthime",
  addresses: "adresat",
  password: "fjalekalimi",
  security: "siguria",
  support: "ndihme",
};

const hashTabs = new Map(Object.entries(tabHashes).map(([tab, hash]) => [hash, tab as Tab]));

export default function AccountPage() {
  const [tab, setTab] = useState<Tab>("orders");
  const [user, setUser] = useState<{ id: string; email: string; displayName: string } | null>(null);
  const [orders, setOrders] = useState<AccountOrder[]>([]);
  const [invoices, setInvoices] = useState<Invoice[]>([]);
  const [returnRequests, setReturnRequests] = useState<ReturnRequest[]>([]);
  const [fulfilments, setFulfilments] = useState<Record<string, Fulfilment>>({});
  const [loading, setLoading] = useState(true);
  const [dataError, setDataError] = useState("");
  const [accountError, setAccountError] = useState("");
  const [loadRevision, setLoadRevision] = useState(0);
  const [signingOut, setSigningOut] = useState(false);
  const [cancelingId, setCancelingId] = useState("");
  const router = useRouter();
  const favorites = useFavorites();

  useEffect(() => {
    const applyHash = () => {
      const hash = window.location.hash.slice(1).toLocaleLowerCase("sq");
      const nextTab = hashTabs.get(hash);
      if (nextTab) setTab(nextTab);
    };
    const timer = window.setTimeout(applyHash, 0);
    window.addEventListener("hashchange", applyHash);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener("hashchange", applyHash);
    };
  }, []);

  useEffect(() => {
    let active = true;
    async function loadAccount() {
      try {
        const accountResponse = await fetch("/api/auth/me", { cache: "no-store" });
        if (accountResponse.status === 401) {
          if (active) {
            setUser(null);
            setAccountError("");
            setLoading(false);
          }
          return;
        }
        if (!accountResponse.ok) throw new Error("account-unavailable");
        const account = await accountResponse.json() as { id: string; email: string; displayName: string };
        if (!active) return;
        setAccountError("");
        setUser(account);

        try {
          const [ordersResponse, invoiceResponse, returnsResponse] = await Promise.all([
            fetch("/api/orders", { cache: "no-store" }),
            fetch("/api/invoices", { cache: "no-store" }),
            fetch("/api/returns", { cache: "no-store" }),
          ]);
          const orderList = ordersResponse.ok
            ? await ordersResponse.json() as AccountOrder[]
            : [];
          if (!active) return;
          setOrders(orderList);
          if (invoiceResponse.ok) setInvoices(await invoiceResponse.json());
          if (returnsResponse.ok) setReturnRequests(await returnsResponse.json());
          if (!ordersResponse.ok || !invoiceResponse.ok || !returnsResponse.ok) {
            setDataError("Disa të dhëna të llogarisë nuk u ngarkuan. Provo përsëri.");
          }
          if (orderList.length) {
            const fulfilmentQuery = new URLSearchParams();
            orderList.slice(0, 50).forEach((order) => fulfilmentQuery.append("orderId", order.id));
            const fulfilmentResponse = await fetch(`/api/fulfilments?${fulfilmentQuery}`, { cache: "no-store" });
            if (fulfilmentResponse.ok) {
              const fulfilmentList = await fulfilmentResponse.json() as Fulfilment[];
              if (active) setFulfilments(Object.fromEntries(fulfilmentList.map((fulfilment) => [fulfilment.orderId, fulfilment])));
            } else if (active) {
              setDataError("Të dhënat e dërgesës nuk u ngarkuan. Provo përsëri.");
            }
          }
        } catch {
          if (active) setDataError("Të dhënat e llogarisë nuk u ngarkuan. Provo përsëri.");
        }
        if (active) setLoading(false);
      } catch {
        if (!active) return;
        setUser(null);
        setAccountError("Shërbimi i llogarisë nuk është i disponueshëm tani. Të dhënat e tua mbeten të sigurta; provo përsëri.");
        setLoading(false);
      }
    }
    void loadAccount();
    return () => { active = false; };
  }, [loadRevision]);

  async function signOut() {
    if (signingOut) return;
    setSigningOut(true);
    try {
      await fetch("/api/auth/logout", { method: "POST" });
      router.replace("/");
      router.refresh();
    } catch {
      setAccountError("Nuk u krye dalja nga llogaria. Provo përsëri.");
      setSigningOut(false);
    }
  }

  async function cancelOrder(id: string) {
    if (cancelingId) return;
    setCancelingId(id);
    setDataError("");
    try {
      const response = await fetch(`/api/orders/${encodeURIComponent(id)}/cancel`, { method: "POST" });
      if (response.ok) {
        setOrders((current) => current.map((order) => order.id === id ? { ...order, status: "CANCELLED" } : order));
      } else {
        setDataError("Porosia nuk u anulua. Provo përsëri.");
      }
    } catch {
      setDataError("Nuk u lidhëm me shërbimin e porosive. Provo përsëri.");
    } finally {
      setCancelingId("");
    }
  }

  function retryAccountLoad() {
    setLoading(true);
    setDataError("");
    setAccountError("");
    setLoadRevision((current) => current + 1);
  }

  function selectTab(nextTab: Tab) {
    setTab(nextTab);
    window.history.replaceState(null, "", `${window.location.pathname}${window.location.search}#${tabHashes[nextTab]}`);
  }

  if (loading) return <main className="auth-page"><section className="account-loading" role="status">Po ngarkojmë llogarinë tënde…</section></main>;
  if (accountError) return <main className="auth-page"><section className="auth-card account-gate">
    <h1>Llogaria s’u ngarkua</h1>
    <p className="auth-lead">{accountError}</p>
    <button className="button auth-submit" type="button" onClick={retryAccountLoad}>Provo përsëri</button>
  </section></main>;
  if (!user) return <main className="auth-page"><section className="auth-card account-gate"><h1>Hyr për të vazhduar</h1><p className="auth-lead">Porositë, kthimet dhe adresat e tua janë të disponueshme vetëm në llogarinë tënde të sigurt.</p><Link className="button auth-submit" href="/login">Hyr ose regjistrohu</Link></section></main>;
  const initials = user.displayName.split(/\s+/).filter(Boolean).slice(0, 2).map((part) => part[0]).join("").toUpperCase();

  return <main className="account-page">
    <section className="account-shell">
      <aside className="account-sidebar">
        <div className="account-avatar">{initials}</div><h1>Mirë se erdhe, {user.displayName.split(" ")[0]}</h1><p className="account-welcome">Faleminderit që je pjesë e Pantreg.</p><p className="account-email">{user.email}</p>
        <nav aria-label="Menyja e llogarisë">{tabs.map((item) => <button key={item.id} type="button" className={tab === item.id ? "active" : ""} aria-current={tab === item.id ? "page" : undefined} onClick={() => selectTab(item.id)}><item.icon className={styles.iconMedium} aria-hidden="true" /><span className="account-tab-label">{item.label}</span>{item.id === "saved" && favorites.productIds.length > 0 && <b className="account-tab-count" aria-label={`${favorites.productIds.length} produkte të ruajtura`}>{favorites.productIds.length}</b>}</button>)}</nav>
        <Link className="seller-link" href="/seller"><span className={styles.sellerPortal}><Store className={styles.iconSmall} aria-hidden="true" />Portali i shitësit</span><ChevronRight className={styles.iconSmall} aria-hidden="true" /></Link>
        <button className="signout" onClick={signOut} disabled={signingOut}>
          {signingOut ? "Po dilet…" : "Dil nga llogaria"}
        </button>
      </aside>
      <div className="account-panel">
        {dataError && <p className="form-error" role="alert">{dataError} <button className="text-button" type="button" onClick={retryAccountLoad}>Provo përsëri</button></p>}
        <MyCouponsBanner />
        {tab === "profile" && <PersonalDetails onSaved={(displayName) => setUser((current) => current ? { ...current, displayName } : current)} />}
        {tab === "orders" && <Orders orders={orders} fulfilments={fulfilments} cancelingId={cancelingId} onCancel={cancelOrder} onSupport={() => selectTab("support")} />}
        {tab === "saved" && <SavedProducts products={favorites.items} productIds={favorites.productIds} pendingIds={favorites.pendingIds} error={favorites.error} ready={favorites.ready} onRemove={favorites.removeFavorite} onRetry={favorites.refresh} />}
        {tab === "reviews" && <CustomerReviews />}
        {tab === "stock-alerts" && <CustomerStockAlerts />}
        {tab === "emails" && <OfferEmails />}
        {tab === "invoices" && <Invoices invoices={invoices} />}
        {tab === "returns" && <Returns requests={returnRequests} />}
        {tab === "addresses" && <Addresses />}
        {tab === "password" && <PasswordChange />}
        {tab === "security" && <SecurityPanel />}
        {tab === "support" && <Support />}
      </div>
    </section>
  </main>;
}

type Invoice = { id: string; orderId: string; status: "DRAFT" | "ISSUED" | "VOID"; totalMinor: number; currency: string; number?: string; issuedAt?: string; documentType?: "INVOICE" | "CREDIT_NOTE"; issuerName?: string };
type Fulfilment = { id: string; orderId: string; status: string; courier: string; trackingNumber?: string; city?: string; updatedAt?: string };

function Orders({ orders, onCancel, onSupport, fulfilments, cancelingId }: { orders: AccountOrder[]; onCancel: (id: string) => void; onSupport: () => void; fulfilments: Record<string, Fulfilment>; cancelingId: string }) {
  return <>
    <div className="panel-title"><h2>Porositë</h2><Link className="outline-button" href="/search">Fillo blerjet</Link></div>
    {!orders.length ? <div className="empty-panel"><span><Package className={styles.iconLarge} aria-hidden="true" /></span><h3>Nuk ke porosi ende</h3><p>Kur të bësh blerjen e parë, do t’i shohësh këtu përditësimet, dokumentet dhe opsionet e ndihmës.</p></div> : <ul className={styles.orderList}>{orders.map((order) => {
      const fulfilment = fulfilments[order.id];
      const lines = order.lines ?? [];
      const itemCount = lines.reduce((sum, line) => sum + line.quantity, 0);
      const canCancel = order.status === "PENDING_INVENTORY" ||
        order.status === "PENDING_FRAUD_REVIEW" ||
        order.status === "PENDING_FINANCE_APPROVAL" ||
        (order.status === "PENDING_PAYMENT" && order.paymentMethod !== "RAIFFEISEN");
      const ended = order.status === "CANCELLED" || order.status === "FAILED";
      return <li key={order.id} className={styles.orderCard}>
        <div className={styles.orderHeader}>
          <span className={styles.orderFacts}>
            {order.createdAt && <span>Porositur më <b className={styles.strong}>{orderDate(order.createdAt)}</b></span>}
            {typeof order.totalMinor === "number" && <span>Totali <b className={styles.orderTotal}>{formatPrice(order.totalMinor, order.currency ?? "EUR")}</b></span>}
            <span className={styles.mono}>#{order.id.slice(0, 8).toUpperCase()}</span>
          </span>
          <span className={cn(styles.orderStatus, ended ? styles.statusEnded : order.status === "CONFIRMED" || order.status === "PAID" ? styles.statusDone : styles.statusPending)}>{orderLabel(order.status)}</span>
        </div>
        <div className={styles.orderBody}>
          <div className={styles.thumbs}>
            {lines.slice(0, 4).map((line) => <span key={line.productId} className={styles.thumb}><OrderLineThumbnail productId={line.productId} /></span>)}
            {lines.length > 4 && <span className={styles.moreThumbs}>+{lines.length - 4}</span>}
            {lines.length === 0 && <span className={styles.placeholderThumb}><Package className={styles.placeholderIcon} aria-hidden="true" /></span>}
          </div>
          <div className={styles.orderText}>
            <p className={styles.orderTitle}>
              {lines[0]?.name || "Porosia jote"}{lines.length > 1 ? ` dhe ${lines.length - 1} ${lines.length === 2 ? "produkt tjetër" : "produkte të tjera"}` : ""}
            </p>
            <p className={styles.orderMeta}>
              {itemCount > 0 && `${itemCount} ${itemCount === 1 ? "artikull" : "artikuj"} · `}
              {fulfilment ? `${fulfilmentLabel(fulfilment.status)}${fulfilment.courier ? ` · ${fulfilment.courier}` : ""}${fulfilment.trackingNumber ? ` · ${fulfilment.trackingNumber}` : ""}` : "Statusi përditësohet sapo të kalojë në hapin tjetër."}
            </p>
          </div>
          <div className={styles.orderActions}>
            <Link className="outline-button" href={`/account/orders/${encodeURIComponent(order.id)}`}>Shiko detajet</Link>
            {lines.length > 0 && <BuyAgainButton lines={lines} />}
            {canCancel ? <button className="text-button" type="button" disabled={cancelingId === order.id} onClick={() => onCancel(order.id)}>{cancelingId === order.id ? "Po anulohet…" : "Anulo porosinë"}</button> : <button className="text-button" type="button" onClick={onSupport}>Kërko ndihmë</button>}
          </div>
        </div>
      </li>;
    })}</ul>}
  </>;
}

function orderLabel(status: string) { return ({ PENDING_INVENTORY: "Po konfirmohet", PENDING_FRAUD_REVIEW: "Porosia po verifikohet", PENDING_PAYMENT: "Në pritje të pagesës", PENDING_FINANCE_APPROVAL: "Në pritje të aprovimit për këste", CONFIRMED: "E konfirmuar — paguhet në dorëzim", PAID: "U pagua", REFUNDED: "U rimbursua", CANCELLED: "U anulua", FAILED: "Nuk u përfundua" } as Record<string, string>)[status] ?? status; }
function fulfilmentLabel(status: string) { return ({ AWAITING_PAYMENT: "Po pret pagesën", READY: "Gati për nisje", DISPATCHED: "U nis", IN_TRANSIT: "Në rrugë", DELIVERED: "U dorëzua", CANCELLED: "U anulua" } as Record<string, string>)[status] ?? status; }

function SavedProducts({
  products,
  productIds,
  pendingIds,
  error,
  ready,
  onRemove,
  onRetry,
}: {
  products: StoreProduct[];
  productIds: string[];
  pendingIds: string[];
  error: string;
  ready: boolean;
  onRemove: (productId: string) => Promise<boolean>;
  onRetry: () => void;
}) {
  const unavailableIds = productIds.filter((id) => !products.some((product) => product.id === id));
  return <>
    <div className="panel-title"><div><h2>Lista e dëshirave</h2><p className="account-panel-lead">Lista ruhet në llogarinë tënde dhe është e disponueshme edhe nga pajisje të tjera.</p></div></div>
    {error && <p className="form-error" role="alert">{error} <button className="text-button" type="button" onClick={onRetry}>Provo përsëri</button></p>}
    {!ready ? (
      <div className="empty-panel"><span><Heart className={styles.iconLarge} aria-hidden="true" /></span><h3>Po ngarkohen preferencat</h3></div>
    ) : !products.length && !unavailableIds.length ? (
      <div className="empty-panel">
        <span><Heart className={styles.iconLarge} aria-hidden="true" /></span>
        <h3>Nuk ke produkte të ruajtura</h3>
        <p>Prek simbolin ♡ te një produkt për ta kthyer në listë dhe ta gjesh më lehtë.</p>
        <Link className="outline-button" href="/search">Shfleto produktet</Link>
      </div>
    ) : (
      <>
      <div className="saved-products-grid">
        {products.map((product) => (
          <article className="saved-product-card" key={product.id}>
            <Link className="saved-product-art" href={`/products/${encodeURIComponent(product.id)}`} aria-label={`Shiko ${product.name}`}>
              <ProductArtwork product={product} />
            </Link>
            <div className="saved-product-copy">
              <small className="product-category">{product.category}</small>
              <h3><Link href={`/products/${encodeURIComponent(product.id)}`}>{product.name}</Link></h3>
              <ProductIdentity product={product} compact />
              <ProductPrice product={product} />
            </div>
            <div className="saved-product-actions">
              <CartButton product={product} compact />
              <FavoriteButton product={product} compact />
              <button className="text-button" type="button" disabled={pendingIds.includes(product.id)} onClick={() => void onRemove(product.id)}>{pendingIds.includes(product.id) ? "Po hiqet…" : "Hiq"}</button>
            </div>
          </article>
        ))}
      </div>
      {unavailableIds.length > 0 && <div className="saved-unavailable-list" aria-label="Produkte që nuk janë aktualisht në katalog">
        {unavailableIds.map((id) => <article className="saved-unavailable" key={id}>
          <div><strong>Produkt jo i disponueshëm</strong><p>Ky produkt nuk shfaqet aktualisht në katalog.</p></div>
          <button className="text-button" type="button" disabled={pendingIds.includes(id)} onClick={() => void onRemove(id)}>{pendingIds.includes(id) ? "Po hiqet…" : "Hiq nga lista"}</button>
        </article>)}
      </div>}
      </>
    )}
  </>;
}

function Invoices({ invoices }: { invoices: Invoice[] }) { return <>
  <div className="panel-title"><h2>Faturat</h2></div>
  {!invoices.length ? <div className="empty-panel"><span><FileText className={styles.iconLarge} aria-hidden="true" /></span><h3>Nuk ke fatura ende</h3><p>Fatura krijohet pasi pagesa e porosisë të konfirmohet. Do ta gjesh këtu dhe në emailin tënd.</p></div> : <div className="invoice-list">{invoices.map((invoice) => <article className="invoice-card" key={invoice.id}><div><span className={`invoice-status ${invoice.status.toLowerCase()}`}>{invoice.status === "ISSUED" ? "E lëshuar" : invoice.status === "DRAFT" ? "Në përgatitje" : "E pavlefshme"}</span><h3>{invoice.documentType === "CREDIT_NOTE" ? "Notë krediti " : ""}{invoice.number ?? `Porosia #${invoice.orderId.slice(0, 8).toUpperCase()}`}</h3>{invoice.issuerName && <p>Shitësi: {invoice.issuerName}</p>}<p>{invoice.issuedAt ? `Lëshuar më ${new Intl.DateTimeFormat("sq-AL", { dateStyle: "medium" }).format(new Date(invoice.issuedAt))}` : "Pritet konfirmimi i pagesës"}</p></div><div className="invoice-actions"><strong>{formatPrice(invoice.totalMinor, invoice.currency)}</strong>{invoice.status === "ISSUED" ? <a className="outline-button" href={`/api/invoices/${encodeURIComponent(invoice.id)}/pdf`}>Shkarko PDF</a> : <span className="invoice-pending">PDF së shpejti</span>}</div></article>)}</div>}
</> }

function Returns({ requests }: { requests: ReturnRequest[] }) {
  const reasonLabel = returnReasonLabel;
  const statusLabel = returnStatusLabel;

  return <>
    <div className="panel-title"><h2>Kthime & rimbursime</h2></div>
    {!requests.length ? (
      <div className="empty-panel"><span><RotateCcw className={styles.iconLarge} aria-hidden="true" /></span><h3>Nuk ke kërkesa ende</h3><p>Kërko kthim nga detajet e një porosie të dorëzuar. Kërkesa do të shfaqet këtu pas dërgimit.</p><Link className="outline-button" href="/account">Shiko porositë</Link></div>
    ) : (
      <div className="invoice-list">{requests.map((request) => <article className="invoice-card return-card" key={request.id}>
        <div><span className={`invoice-status ${request.status.toLowerCase()}`}>{statusLabel(request.status)}</span><h3>Porosia #{request.orderId.slice(0, 8).toUpperCase()}</h3><p>{reasonLabel(request.reason)}{request.details ? ` · ${request.details}` : ""}</p>{request.decisionNote && <p className="return-decision-note">{request.decisionNote}</p>}</div>
        <div className="invoice-actions"><Link className="outline-button" href={`/account/orders/${encodeURIComponent(request.orderId)}`}>Shiko porosinë</Link></div>
      </article>)}</div>
    )}
    <div className="policy-note"><b>Miratimi i kthimit nuk është rimbursim.</b><span>Pagesa kthehet vetëm pasi kthimi të përpunohet dhe të konfirmohet veçmas.</span></div>
  </>;
}
type CustomerReviewItem = {
  productId: string;
  orderId: string;
  reviewId?: string;
  rating?: number;
  body?: string;
  status: "NOT_REVIEWED" | "PENDING" | "APPROVED" | "REJECTED";
  productName?: string;
};

function CustomerReviews() {
  const [items, setItems] = useState<CustomerReviewItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    async function loadReviews() {
      try {
        const response = await fetch("/api/reviews", { cache: "no-store" });
        if (!response.ok) throw new Error("Vlerësimet e tua nuk u ngarkuan.");
        const result = await response.json() as { items?: CustomerReviewItem[] };
        const purchases = Array.isArray(result.items) ? result.items : [];
        const enriched = await Promise.all(purchases.map(async (item) => {
          try {
            const productResponse = await fetch(`/api/products/${encodeURIComponent(item.productId)}`, { cache: "no-store" });
            if (!productResponse.ok) return item;
            const product = await productResponse.json() as { name?: unknown };
            return typeof product.name === "string" ? { ...item, productName: product.name } : item;
          } catch {
            return item;
          }
        }));
        if (active) setItems(enriched);
      } catch {
        if (active) setError("Vlerësimet e tua nuk u ngarkuan. Provo përsëri.");
      } finally {
        if (active) setLoading(false);
      }
    }
    void loadReviews();
    return () => { active = false; };
  }, []);

  function updateReview(productId: string, review: { id: string; rating: number; body: string; status: string }) {
    setItems((current) => current.map((item) => item.productId === productId
      ? { ...item, reviewId: review.id, rating: review.rating, body: review.body, status: review.status as CustomerReviewItem["status"] }
      : item));
  }

  return <>
    <div className="panel-title"><div><h2>Vlerësimet e mia</h2><p className="account-panel-lead">Vlerëso produktet e blera; vlerësimet publikohen pasi të shqyrtohen.</p></div></div>
    {error && <p className="form-error" role="alert">{error}</p>}
    {loading ? <p role="status">Po ngarkohen produktet e blera…</p>
      : items.length === 0 ? <div className="empty-panel"><span><Star className={styles.iconLarge} aria-hidden="true" /></span><h3>Nuk ke produkte të blera për të vlerësuar</h3><p>Produktet e porosive të tua do të shfaqen këtu pasi të regjistrohen.</p><Link className="outline-button" href="/search">Shfleto produktet</Link></div>
      : <div className="customer-review-list">{items.map((item) => <CustomerReviewCard key={item.productId} item={item} onSubmitted={updateReview} />)}</div>}
  </>;
}

function CustomerReviewCard({ item, onSubmitted }: { item: CustomerReviewItem; onSubmitted: (productId: string, review: { id: string; rating: number; body: string; status: string }) => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const productHref = `/products/${encodeURIComponent(item.productId)}`;

  async function submitReview(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    setBusy(true);
    setError("");
    const form = new FormData(event.currentTarget);
    const rating = Number(form.get("rating"));
    const body = String(form.get("body") ?? "");
    try {
      const response = await fetch("/api/reviews", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ productId: item.productId, rating, body }),
      });
      const result = await response.json() as { id?: string; rating?: number; body?: string; status?: string; error?: string };
      if (!response.ok || !result.id || !result.rating || !result.body || !result.status) {
        throw new Error(result.error ?? "Vlerësimi nuk u dërgua. Provo përsëri.");
      }
      onSubmitted(item.productId, { id: result.id, rating: result.rating, body: result.body, status: result.status });
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Vlerësimi nuk u dërgua. Provo përsëri.");
    } finally {
      setBusy(false);
    }
  }

  return <article className="customer-review-card">
    <div className="customer-review-heading">
      <div><h3><Link href={productHref}>{item.productName ?? "Produkt i blerë"}</Link></h3><small>Porosia #{item.orderId.slice(0, 8).toUpperCase()}</small></div>
      {item.status !== "NOT_REVIEWED" && <span className={`customer-review-status ${item.status.toLowerCase()}`}>
        {item.status === "PENDING" ? "Në shqyrtim" : item.status === "APPROVED" ? "Publikuar" : "Nuk u aprovua"}
      </span>}
    </div>
    {item.status === "NOT_REVIEWED" ? <form className="customer-review-form" onSubmit={submitReview} aria-busy={busy}>
      <label>Vlerësimi<select name="rating" defaultValue="5"><option value="5">5 — Shkëlqyeshëm</option><option value="4">4 — Shumë mirë</option><option value="3">3 — Mirë</option><option value="2">2 — Mesatar</option><option value="1">1 — Dobët</option></select></label>
      <label>Përshtypja jote<textarea name="body" required minLength={2} maxLength={2000} rows={3} placeholder="Ndaj përvojën tënde me këtë produkt." /></label>
      {error && <p className="form-error" role="alert">{error}</p>}
      <button className="outline-button" type="submit" disabled={busy}>{busy ? "Po dërgohet…" : "Dërgo vlerësimin"}</button>
    </form> : <div className="customer-review-submitted">
      <p className="review-stars" aria-label={`${item.rating ?? 0} nga 5 yje`}>{"★".repeat(item.rating ?? 0)}{"☆".repeat(5 - (item.rating ?? 0))}</p>
      <p>{item.body}</p>
      {item.status === "REJECTED" && <small>Ky vlerësim nuk mund të publikohet. Kontakto ndihmën nëse mendon se është gabim.</small>}
    </div>}
  </article>;
}

type CustomerStockAlert = {
  productId: string;
  status: "ACTIVE" | "NOTIFIED";
  createdAt: string;
  notifiedAt?: string;
  productName?: string;
};

function CustomerStockAlerts() {
  const [items, setItems] = useState<CustomerStockAlert[]>([]);
  const [loading, setLoading] = useState(true);
  const [busyProduct, setBusyProduct] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    async function loadAlerts() {
      try {
        const response = await fetch("/api/stock-alerts", { cache: "no-store" });
        if (!response.ok) throw new Error("alerts-unavailable");
        const result = await response.json() as { items?: unknown[] };
        const alerts = (Array.isArray(result.items) ? result.items : []).filter((item): item is CustomerStockAlert =>
          !!item && typeof item === "object" &&
          "productId" in item && typeof item.productId === "string" &&
          "createdAt" in item && typeof item.createdAt === "string" &&
          "status" in item && (item.status === "ACTIVE" || item.status === "NOTIFIED"),
        );
        const enriched = await Promise.all(alerts.map(async (item) => {
          try {
            const productResponse = await fetch(`/api/products/${encodeURIComponent(item.productId)}`, { cache: "no-store" });
            if (!productResponse.ok) return item;
            const product = await productResponse.json() as { name?: unknown };
            return typeof product.name === "string" ? { ...item, productName: product.name } : item;
          } catch {
            return item;
          }
        }));
        if (active) setItems(enriched);
      } catch {
        if (active) setError("Njoftimet e stokut nuk u ngarkuan. Provo përsëri.");
      } finally {
        if (active) setLoading(false);
      }
    }
    void loadAlerts();
    return () => { active = false; };
  }, []);

  async function removeAlert(productId: string) {
    if (busyProduct) return;
    setBusyProduct(productId);
    setError("");
    try {
      const response = await fetch(`/api/stock-alerts/${encodeURIComponent(productId)}`, { method: "DELETE" });
      if (!response.ok) throw new Error("remove-failed");
      setItems((current) => current.filter((item) => item.productId !== productId));
    } catch {
      setError("Njoftimi nuk u hoq. Provo përsëri.");
    } finally {
      setBusyProduct("");
    }
  }

  return <>
    <div className="panel-title"><div><h2>Njoftimet e stokut</h2><p className="account-panel-lead">Menaxho produktet që po pret të kthehen në stok.</p></div></div>
    {error && <p className="form-error" role="alert">{error}</p>}
    {loading ? <p role="status">Po ngarkohen njoftimet…</p>
      : items.length === 0 ? <div className="empty-panel"><span><BellRing className={styles.iconLarge} aria-hidden="true" /></span><h3>Nuk ke njoftime aktive</h3><p>Në faqen e një produkti që nuk është në stok, zgjidh “Njoftomë kur të kthehet”.</p><Link className="outline-button" href="/search">Shfleto produktet</Link></div>
      : <div className="stock-alert-list">{items.map((item) => <article className="stock-alert-card" key={item.productId}>
        <div>
          <h3><Link href={`/products/${encodeURIComponent(item.productId)}`}>{item.productName ?? "Produkt i ndjekur"}</Link></h3>
          <p>{item.status === "ACTIVE" ? "Po presim rikthimin në stok." : "Ky produkt u kthye në stok."}</p>
        </div>
        <span className={`customer-review-status ${item.status === "NOTIFIED" ? "approved" : ""}`}>
          {item.status === "ACTIVE" ? "Njoftimi aktiv" : "U kthye në stok"}
        </span>
        <button className="text-button" type="button" onClick={() => removeAlert(item.productId)} disabled={busyProduct !== ""}>
          {busyProduct === item.productId ? "Po hiqet…" : item.status === "ACTIVE" ? "Hiq njoftimin" : "Hiq nga lista"}
        </button>
      </article>)}</div>}
  </>;
}

type CustomerProfile = {
  email: string;
  firstName: string;
  lastName: string;
  birthDate: string;
  gender: "" | "MALE" | "FEMALE";
  phone: string;
  displayName: string;
};

function PersonalDetails({ onSaved }: { onSaved: (displayName: string) => void }) {
  const [profile, setProfile] = useState<CustomerProfile | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  useEffect(() => {
    let active = true;
    fetch("/api/auth/profile", { cache: "no-store" })
      .then(async (response) => {
        if (!response.ok) throw new Error("Të dhënat personale nuk u ngarkuan.");
        const data = await response.json() as CustomerProfile;
        if (active) setProfile(data);
      })
      .catch(() => { if (active) setError("Të dhënat personale nuk u ngarkuan. Provo përsëri."); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, []);

  async function saveProfile(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    setBusy(true);
    setError("");
    setMessage("");
    const form = new FormData(event.currentTarget);
    const body = {
      firstName: String(form.get("firstName") ?? ""),
      lastName: String(form.get("lastName") ?? ""),
      birthDate: String(form.get("birthDate") ?? ""),
      gender: String(form.get("gender") ?? ""),
      phone: String(form.get("phone") ?? ""),
    };
    try {
      const response = await fetch("/api/auth/profile", {
        method: "PUT",
        headers: { "content-type": "application/json" },
        body: JSON.stringify(body),
      });
      const result = await response.json() as CustomerProfile & { error?: string };
      if (!response.ok) throw new Error(result.error ?? "Të dhënat nuk u ruajtën. Provo përsëri.");
      setProfile(result);
      onSaved(result.displayName);
      setMessage("Të dhënat personale u ruajtën.");
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Të dhënat nuk u ruajtën. Provo përsëri.");
    } finally {
      setBusy(false);
    }
  }

  return <>
    <div className="panel-title"><div><h2>Të dhënat tuaja personale</h2><p className="account-panel-lead">Përditëso informacionin që përdorim për llogarinë dhe porositë e tua.</p></div></div>
    {loading ? <p role="status">Po ngarkohen të dhënat…</p> : profile ? <form className="account-data-form" onSubmit={saveProfile} aria-busy={busy}>
      <div className="field-grid two">
        <label>Emri <span aria-hidden="true">*</span><input required name="firstName" maxLength={100} defaultValue={profile.firstName} autoComplete="given-name" /></label>
        <label>Mbiemri <span aria-hidden="true">*</span><input required name="lastName" maxLength={100} defaultValue={profile.lastName} autoComplete="family-name" /></label>
      </div>
      <label>Email <span aria-hidden="true">*</span><input type="email" value={profile.email} readOnly aria-describedby="account-email-note" /></label>
      <small id="account-email-note">Emaili i verifikuar nuk mund të ndryshohet nga kjo faqe.</small>
      <label>Numri i telefonit<input name="phone" type="tel" maxLength={50} autoComplete="tel" defaultValue={profile.phone} /></label>
      <div className="field-grid two">
        <label>Data e lindjes<input name="birthDate" type="date" max={new Date().toISOString().slice(0, 10)} defaultValue={profile.birthDate} autoComplete="bday" /></label>
        <label>Gjinia<select name="gender" defaultValue={profile.gender}><option value="">Nuk dëshiroj ta tregoj</option><option value="MALE">Mashkull</option><option value="FEMALE">Femër</option></select></label>
      </div>
      {error && <p className="form-error" role="alert">{error}</p>}
      {message && <p className="auth-message" role="status">{message}</p>}
      <button className="button" type="submit" disabled={busy}>{busy ? "Po ruhet…" : "Ruaj të dhënat"}</button>
    </form> : <p className="form-error" role="alert">{error}</p>}
  </>;
}

type CustomerAddress = {
  id: string;
  label: string;
  recipient: string;
  phone: string;
  street: string;
  city: string;
  postalCode: string;
  note: string;
  isDefault: boolean;
  createdAt: string;
};

function Addresses() {
  const [addresses, setAddresses] = useState<CustomerAddress[]>([]);
  const [loading, setLoading] = useState(true);
  const [adding, setAdding] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busyId, setBusyId] = useState("");

  useEffect(() => {
    let active = true;
    fetch("/api/auth/addresses", { cache: "no-store" })
      .then(async (response) => {
        if (!response.ok) throw new Error("Adresat e ruajtura nuk u ngarkuan.");
        const result = await response.json() as CustomerAddress[];
        if (active) setAddresses(result);
      })
      .catch(() => { if (active) setError("Adresat e ruajtura nuk u ngarkuan. Provo përsëri."); })
      .finally(() => { if (active) setLoading(false); });
    return () => { active = false; };
  }, []);

  function updateAddress(updated: CustomerAddress) {
    setAddresses((current) => {
      const next = current.map((address) => ({ ...address, isDefault: updated.isDefault ? false : address.isDefault }));
      const index = next.findIndex((address) => address.id === updated.id);
      if (index >= 0) next[index] = updated;
      else next.unshift(updated);
      return next.sort((a, b) => Number(b.isDefault) - Number(a.isDefault));
    });
    setAdding(false);
    setNotice("Adresa u ruajt.");
    setError("");
  }

  async function setDefault(address: CustomerAddress) {
    if (busyId) return;
    setBusyId(address.id);
    setError("");
    try {
      const response = await fetch(`/api/auth/addresses/${encodeURIComponent(address.id)}`, {
        method: "PUT",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ ...address, isDefault: true }),
      });
      const result = await response.json() as CustomerAddress & { error?: string };
      if (!response.ok) throw new Error(result.error ?? "Adresa e parazgjedhur nuk u ndryshua.");
      updateAddress(result);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Adresa e parazgjedhur nuk u ndryshua.");
    } finally {
      setBusyId("");
    }
  }

  async function removeAddress(id: string) {
    if (busyId) return;
    setBusyId(id);
    setError("");
    try {
      const response = await fetch(`/api/auth/addresses/${encodeURIComponent(id)}`, { method: "DELETE" });
      if (!response.ok) {
        const result = await response.json() as { error?: string };
        throw new Error(result.error ?? "Adresa nuk u fshi.");
      }
      setAddresses((current) => {
        const removed = current.find((address) => address.id === id);
        const remaining = current.filter((address) => address.id !== id);
        if (removed?.isDefault && remaining.length) remaining[0] = { ...remaining[0], isDefault: true };
        return remaining;
      });
      setNotice("Adresa u fshi.");
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Adresa nuk u fshi.");
    } finally {
      setBusyId("");
    }
  }

  return <>
    <div className="panel-title"><div><h2>Adresat e mia</h2><p className="account-panel-lead">Ruaji adresat e dorëzimit dhe zgjidhi më shpejt në arkë.</p></div><button className="outline-button" type="button" onClick={() => { setAdding((current) => !current); setNotice(""); }}>{adding ? "Anulo" : "Shto adresë"}</button></div>
    {error && <p className="form-error" role="alert">{error}</p>}
    {notice && <p className="auth-message" role="status">{notice}</p>}
    {adding && <AddressEditor onSaved={updateAddress} onCancel={() => setAdding(false)} />}
    {loading ? <p role="status">Po ngarkohen adresat…</p> : addresses.length === 0 && !adding ? <div className="empty-panel"><span><MapPin className={styles.iconLarge} aria-hidden="true" /></span><h3>Nuk ke adresa të ruajtura</h3><p>Shto një adresë që të mos i plotësosh të dhënat e dërgesës nga e para në çdo porosi.</p><button className="outline-button" type="button" onClick={() => setAdding(true)}>Shto adresën e parë</button></div> : <div className="saved-address-list">{addresses.map((address) => <article className="saved-address" key={address.id}>
      <div className="saved-address-top"><div><h3>{address.label}</h3>{address.isDefault && <span className="address-default-badge">E parazgjedhur</span>}</div><div className="saved-address-actions">{!address.isDefault && <button className="text-button" type="button" disabled={busyId === address.id} onClick={() => void setDefault(address)}>Bëje parazgjedhje</button>}<button className="text-button danger-text" type="button" disabled={busyId === address.id} onClick={() => void removeAddress(address.id)}>{busyId === address.id ? "Duke përpunuar…" : "Fshi"}</button></div></div>
      <p>{address.recipient} · {address.phone}<br />{address.street}<br />{address.city}{address.postalCode ? `, ${address.postalCode}` : ""}</p>
      {address.note && <small>Shënim për korrierin: {address.note}</small>}
      <details className="address-edit-details"><summary>Ndrysho adresën</summary><AddressEditor address={address} onSaved={updateAddress} /></details>
    </article>)}</div>}
  </>;
}

function AddressEditor({ address, onSaved, onCancel }: { address?: CustomerAddress; onSaved: (address: CustomerAddress) => void; onCancel?: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submitAddress(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    setBusy(true);
    setError("");
    const form = new FormData(event.currentTarget);
    const body = {
      label: String(form.get("label") ?? ""),
      recipient: String(form.get("recipient") ?? ""),
      phone: String(form.get("phone") ?? ""),
      street: String(form.get("street") ?? ""),
      city: String(form.get("city") ?? ""),
      postalCode: String(form.get("postalCode") ?? ""),
      note: String(form.get("note") ?? ""),
      isDefault: form.get("isDefault") === "on",
    };
    try {
      const response = await fetch(address ? `/api/auth/addresses/${encodeURIComponent(address.id)}` : "/api/auth/addresses", {
        method: address ? "PUT" : "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify(body),
      });
      const result = await response.json() as CustomerAddress & { error?: string };
      if (!response.ok) throw new Error(result.error ?? "Adresa nuk u ruajt. Kontrollo të dhënat.");
      onSaved(result);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Adresa nuk u ruajt. Provo përsëri.");
    } finally {
      setBusy(false);
    }
  }

  return <form className="account-data-form address-editor" onSubmit={submitAddress} aria-busy={busy}>
    <div className="field-grid two">
      <label>Emërtimi<input name="label" required maxLength={60} placeholder="p.sh. Shtëpia" defaultValue={address?.label} /></label>
      <label>Marrësi<input name="recipient" required maxLength={160} autoComplete="name" defaultValue={address?.recipient} /></label>
    </div>
    <label>Numri i telefonit<input name="phone" required type="tel" maxLength={50} autoComplete="tel" defaultValue={address?.phone} /></label>
    <label>Adresa<input name="street" required maxLength={300} autoComplete="street-address" defaultValue={address?.street} /></label>
    <div className="field-grid two">
      <label>Qyteti<input name="city" required maxLength={120} autoComplete="address-level2" defaultValue={address?.city} /></label>
      <label>Kodi postar<input name="postalCode" maxLength={32} autoComplete="postal-code" defaultValue={address?.postalCode} /></label>
    </div>
    <label>Shënim për korrierin <span>(opsionale)</span><textarea name="note" maxLength={1000} rows={2} defaultValue={address?.note} /></label>
    <label className="account-checkbox"><input type="checkbox" name="isDefault" defaultChecked={address?.isDefault ?? !address} /> Përdore si adresë të parazgjedhur</label>
    {error && <p className="form-error" role="alert">{error}</p>}
    <div className="address-editor-actions"><button className="button" type="submit" disabled={busy}>{busy ? "Po ruhet…" : address ? "Ruaj ndryshimet" : "Ruaj adresën"}</button>{onCancel && <button className="text-button" type="button" onClick={onCancel}>Anulo</button>}</div>
  </form>;
}

/**
 * "Email me offers": price drops on saved products, the cart reminder and the
 * first-order coupon email. Off unless the customer turns it on; order and
 * account emails, and stock alerts they asked for, are not affected.
 */
function OfferEmails() {
  const [optIn, setOptIn] = useState<boolean | null>(null);
  const [saving, setSaving] = useState(false);
  const [status, setStatus] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    let active = true;
    fetch("/api/auth/preferences", { cache: "no-store" })
      .then(async (response) => {
        if (!response.ok) throw new Error();
        const body = await response.json() as { offersOptIn?: boolean };
        if (active) setOptIn(body.offersOptIn === true);
      })
      .catch(() => { if (active) setError("Cilësimi nuk u ngarkua. Rifresko faqen."); });
    return () => { active = false; };
  }, []);

  async function change(next: boolean) {
    setSaving(true); setError(""); setStatus("");
    try {
      const response = await fetch("/api/auth/preferences", {
        method: "PUT", headers: { "content-type": "application/json" }, body: JSON.stringify({ offersOptIn: next }),
      });
      if (!response.ok) throw new Error();
      setOptIn(next);
      setStatus(next ? "Do të marrësh emaila me oferta." : "Nuk do të marrësh më emaila me oferta.");
    } catch {
      setError("Cilësimi nuk u ruajt. Provo përsëri.");
    } finally {
      setSaving(false);
    }
  }

  return <section>
    <div className="panel-title"><div><h2>Emailat me oferta</h2><p className="account-panel-lead">Zgjidh nëse do të të shkruajmë për oferta. Emailat për porositë, llogarinë dhe njoftimet e stokut që kërkon vetë vijnë gjithmonë.</p></div></div>
    {optIn === null && !error ? <p className="detail-empty">Po ngarkohet…</p> : (
      <label className="checkbox-row">
        <input type="checkbox" checked={optIn === true} disabled={saving || optIn === null} onChange={(event) => void change(event.currentTarget.checked)} />
        <span><strong>Më dërgo oferta me email</strong><br />Kur një produkt që ke ruajtur lirohet 10% ose më shumë, kur lë produkte në shportë për disa orë, dhe kuponi i porosisë së parë.</span>
      </label>
    )}
    {status && <p className="auth-message" role="status">{status}</p>}
    {error && <p className="form-error" role="alert">{error}</p>}
  </section>;
}

function PasswordChange() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  async function changePassword(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    setBusy(true);
    setError("");
    setMessage("");
    const form = event.currentTarget;
    const values = new FormData(form);
    const currentPassword = String(values.get("currentPassword") ?? "");
    const newPassword = String(values.get("newPassword") ?? "");
    const confirmPassword = String(values.get("confirmPassword") ?? "");
    if (newPassword !== confirmPassword) {
      setError("Fjalëkalimet e reja nuk përputhen.");
      setBusy(false);
      return;
    }
    try {
      const response = await fetch("/api/auth/password", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ currentPassword, newPassword, confirmPassword }),
      });
      const result = await response.json() as { error?: string };
      if (!response.ok) throw new Error(result.error ?? "Fjalëkalimi nuk u ndryshua. Provo përsëri.");
      form.reset();
      setMessage("Fjalëkalimi u ndryshua. Llogaria u çkyç nga pajisjet e tjera.");
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Fjalëkalimi nuk u ndryshua. Provo përsëri.");
    } finally {
      setBusy(false);
    }
  }

  return <>
    <div className="panel-title"><div><h2>Ndrysho fjalëkalimin</h2><p className="account-panel-lead">Për sigurinë tënde, kërkojmë fjalëkalimin aktual përpara ndryshimit.</p></div></div>
    <form className="account-data-form password-change-form" onSubmit={changePassword} aria-busy={busy}>
      <label>Fjalëkalimi aktual<input required name="currentPassword" type="password" autoComplete="current-password" maxLength={128} /></label>
      <label>Fjalëkalimi i ri<input required name="newPassword" type="password" autoComplete="new-password" minLength={12} maxLength={128} /><small>Përdor të paktën 12 karaktere.</small></label>
      <label>Konfirmo fjalëkalimin e ri<input required name="confirmPassword" type="password" autoComplete="new-password" minLength={12} maxLength={128} /></label>
      {error && <p className="form-error" role="alert">{error}</p>}
      {message && <p className="auth-message" role="status">{message}</p>}
      <button className="button" type="submit" disabled={busy}>{busy ? "Po ndryshohet…" : "Ruaj fjalëkalimin e ri"}</button>
    </form>
  </>;
}

function Support() {
  return <>
    <div className="panel-title"><h2>Ndihmë & kontakt</h2></div>
    <div className="support-grid">
      <article><span>◌</span><h3>Gjurmimi i porosisë</h3><p>Kontrollo statusin dhe përditësimet e dërgesës nga Porositë.</p></article>
      <article><span>↶</span><h3>Kthimet</h3><p>Kontrollo kushtet dhe nis kërkesën nga detajet e një porosie të dorëzuar.</p></article>
      <article><span>✉</span><h3>Email</h3><p>Na shkruaj për ndihmë me porosinë, pagesën ose kthimin.</p></article>
    </div>
    <div className="chat-box">
      <div><span className="online-dot" /> Kontakto Pantreg</div>
      <a className="button" href={`mailto:${business.supportEmail}`}>Shkruaj me email <span aria-hidden="true">→</span></a>
    </div>
  </>;
}
