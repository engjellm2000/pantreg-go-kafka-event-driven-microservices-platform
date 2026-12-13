import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowRight, ChevronLeft } from "@/components/icons";
import { Alert, Badge, PageHeader } from "@/components/ui/primitives";
import { formatPrice } from "../../../format-price";
import { returnReasonLabel } from "../../../return-requests";
import {
  formatWhen, fraudDecisionLabel, orderNumber, orderStatusLabel, paymentMethodLabel, returnStatusLabel,
  shipmentStatusLabel, statusTone,
} from "../../labels";
import { allowed } from "../../staff";
import { adminGet, requirePermission } from "../../staff-session";
import styles from "../order-detail.module.css";

type OrderDetail = {
  id: string;
  status: string;
  paymentMethod: string;
  fraudDecision: string;
  totalMinor: number;
  currency: string;
  capturedProviderReference?: string;
  breakdown?: { subtotalMinor: number; shippingMinor: number; discountMinor: number; vatMinor: number; couponCode?: string };
  createdAt: string;
  updatedAt: string;
  contact: { name: string; email: string; phone: string };
  delivery: { address: string; city: string; postalCode: string; note?: string };
  lines: { productId: string; name: string; quantity: number; unitPriceMinor: number; merchantName: string }[];
};
type Shipment = { id: string; sellerName: string; status: string; courier?: string; trackingNumber?: string; itemCount: number; updatedAt: string };
type ReturnRow = { id: string; reason: string; details?: string; status: string; decisionNote?: string; createdAt: string; refundIbanLast4?: string };

const idPattern = /^[A-Za-z0-9_-]{1,128}$/;

export async function generateMetadata({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return { title: `Porosia ${orderNumber(id)} · Paneli i administrimit` };
}

export default async function AdminOrderPage({ params }: { params: Promise<{ id: string }> }) {
  const staff = await requirePermission("orders.read");
  const { id } = await params;
  if (!idPattern.test(id)) notFound();
  const query = `orderId=${encodeURIComponent(id)}`;
  const canSeeShipments = allowed(staff.role, "shipments.read");
  const canSeeReturns = allowed(staff.role, "returns.read");
  const [order, shipments, returns] = await Promise.all([
    adminGet<OrderDetail>(`/v1/admin/orders/${encodeURIComponent(id)}`),
    canSeeShipments ? adminGet<{ items: Shipment[] }>(`/v1/admin/shipments?${query}`) : null,
    canSeeReturns ? adminGet<ReturnRow[]>(`/v1/admin/returns?${query}`) : null,
  ]);
  if (order.status === 404) notFound();
  const back = (
    <Link href="/admin/orders" className={styles.back}>
      <ChevronLeft aria-hidden="true" /> Porositë
    </Link>
  );
  if (!order.body) {
    return (
      <div className={styles.page}>
        {back}
        <Alert tone="danger" role="alert">Porosia nuk u ngarkua. Rifresko faqen pas pak.</Alert>
      </div>
    );
  }
  const detail = order.body;
  const money = (minor: number) => formatPrice(minor, detail.currency);
  const shipmentRows = shipments?.body?.items ?? [];
  const returnRows = returns?.body ?? [];
  const links = [
    detail.fraudDecision === "REVIEW" && allowed(staff.role, "fraud.decide") && { href: "/admin/fraud", label: "Shqyrto porosinë" },
    canSeeShipments && shipmentRows.length > 0 && { href: `/admin/shipments?${query}`, label: "Dërgesat" },
    canSeeReturns && returnRows.length > 0 && { href: `/admin/returns?${query}`, label: "Kthimet" },
    allowed(staff.role, "refunds.manage") && returnRows.some((row) => row.status === "RECEIVED") && { href: "/admin/refunds", label: "Rimbursimet" },
  ].filter((link): link is { href: string; label: string } => Boolean(link));

  return (
    <div className={styles.page}>
      {back}
      <PageHeader
        eyebrow={`Krijuar më ${formatWhen(detail.createdAt)}`}
        title={`Porosia ${orderNumber(detail.id)}`}
        description={<Badge tone={statusTone(detail.status)}>{orderStatusLabel(detail.status)}</Badge>}
        actions={<p className={styles.total}>{money(detail.totalMinor)}</p>}
      />
      {links.length > 0 && (
        <nav aria-label="Puna për këtë porosi" className={styles.links}>
          {links.map((link) => (
            <Link key={link.href} href={link.href} className={styles.chip}>
              {link.label} <ArrowRight aria-hidden="true" />
            </Link>
          ))}
        </nav>
      )}
      <div className={styles.grid}>
        <section className={styles.card} aria-labelledby="order-lines">
          <h2 id="order-lines" className={styles.cardTitle}>Artikujt</h2>
          <ul className={styles.lines}>
            {detail.lines.map((line, index) => (
              <li key={`${line.productId}-${index}`} className={styles.line}>
                <div>
                  <p className={styles.lineName}>{line.name}</p>
                  <p className={styles.subtle}>Shitësi: {line.merchantName || "—"}</p>
                </div>
                <p className={styles.lineAmount}>
                  {line.quantity} × {money(line.unitPriceMinor)}
                  <strong>{money(line.quantity * line.unitPriceMinor)}</strong>
                </p>
              </li>
            ))}
          </ul>
          {detail.breakdown && (
            <dl className={styles.breakdown}>
              <div><dt>Nëntotali</dt><dd>{money(detail.breakdown.subtotalMinor)}</dd></div>
              <div><dt>Transporti</dt><dd>{money(detail.breakdown.shippingMinor)}</dd></div>
              {detail.breakdown.discountMinor > 0 && (
                <div>
                  <dt>Zbritja{detail.breakdown.couponCode ? ` (${detail.breakdown.couponCode})` : ""}</dt>
                  <dd>−{money(detail.breakdown.discountMinor)}</dd>
                </div>
              )}
              <div><dt>TVSH e përfshirë</dt><dd>{money(detail.breakdown.vatMinor)}</dd></div>
              <div className={styles.grandTotal}><dt>Totali</dt><dd>{money(detail.totalMinor)}</dd></div>
            </dl>
          )}
        </section>

        <div className={styles.side}>
          <section className={styles.card} aria-labelledby="order-customer">
            <h2 id="order-customer" className={styles.cardTitle}>Klienti dhe dorëzimi</h2>
            <dl className={styles.facts}>
              <div><dt>Emri</dt><dd>{detail.contact.name}</dd></div>
              <div><dt>Email</dt><dd><a href={`mailto:${detail.contact.email}`}>{detail.contact.email}</a></dd></div>
              <div><dt>Telefoni</dt><dd><a href={`tel:${detail.contact.phone}`}>{detail.contact.phone}</a></dd></div>
              <div>
                <dt>Adresa</dt>
                <dd>{detail.delivery.address}, {detail.delivery.postalCode} {detail.delivery.city}</dd>
              </div>
              {detail.delivery.note && <div><dt>Shënim</dt><dd>{detail.delivery.note}</dd></div>}
            </dl>
          </section>
          <section className={styles.card} aria-labelledby="order-payment">
            <h2 id="order-payment" className={styles.cardTitle}>Pagesa dhe rreziku</h2>
            <dl className={styles.facts}>
              <div><dt>Mënyra</dt><dd>{paymentMethodLabel(detail.paymentMethod)}</dd></div>
              {detail.capturedProviderReference && <div><dt>Referenca</dt><dd className={styles.mono}>{detail.capturedProviderReference}</dd></div>}
              <div>
                <dt>Vlerësimi i rrezikut</dt>
                <dd><Badge tone={statusTone(detail.fraudDecision)}>{fraudDecisionLabel(detail.fraudDecision)}</Badge></dd>
              </div>
            </dl>
          </section>
        </div>
      </div>

      {canSeeShipments && (
        <section className={styles.card} aria-labelledby="order-shipments">
          <h2 id="order-shipments" className={styles.cardTitle}>Dërgesat</h2>
          {shipments?.body === null ? (
            <p className={styles.subtle}>Dërgesat nuk u ngarkuan.</p>
          ) : shipmentRows.length === 0 ? (
            <p className={styles.subtle}>Ende s&apos;ka dërgesa për këtë porosi.</p>
          ) : (
            <ul className={styles.rows}>
              {shipmentRows.map((shipment) => (
                <li key={shipment.id} className={styles.row}>
                  <div>
                    <p className={styles.lineName}>{shipment.sellerName}</p>
                    <p className={styles.subtle}>
                      {shipment.itemCount === 1 ? "1 artikull" : `${shipment.itemCount} artikuj`} · përditësuar {formatWhen(shipment.updatedAt)}
                    </p>
                    {shipment.trackingNumber && (
                      <p className={styles.subtle}>{shipment.courier} · <span className={styles.mono}>{shipment.trackingNumber}</span></p>
                    )}
                  </div>
                  <Badge tone={statusTone(shipment.status)}>{shipmentStatusLabel(shipment.status)}</Badge>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}

      {canSeeReturns && (
        <section className={styles.card} aria-labelledby="order-returns">
          <h2 id="order-returns" className={styles.cardTitle}>Kthimet</h2>
          {returns?.body === null ? (
            <p className={styles.subtle}>Kthimet nuk u ngarkuan.</p>
          ) : returnRows.length === 0 ? (
            <p className={styles.subtle}>Klienti nuk ka kërkuar kthim.</p>
          ) : (
            <ul className={styles.rows}>
              {returnRows.map((row) => (
                <li key={row.id} className={styles.row}>
                  <div>
                    <p className={styles.lineName}>{returnReasonLabel(row.reason)}</p>
                    <p className={styles.subtle}>Kërkuar më {formatWhen(row.createdAt)}</p>
                    {row.details && <p className={styles.quote}>{row.details}</p>}
                    {row.decisionNote && <p className={styles.subtle}>Vendimi: {row.decisionNote}</p>}
                    {row.refundIbanLast4 && <p className={styles.subtle}>Rimbursimi në llogarinë që mbaron me {row.refundIbanLast4}</p>}
                  </div>
                  <Badge tone={statusTone(row.status)}>{returnStatusLabel(row.status)}</Badge>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}
    </div>
  );
}
