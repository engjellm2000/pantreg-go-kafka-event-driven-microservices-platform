"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { formatPrice } from "../format-price";
import styles from "./seller-statistics.module.css";

type Listing = {
  productId: string;
  name: string;
  views: number;
  cartAdds: number;
  orders: number;
  units: number;
  revenueMinor: number;
};
type Day = { day: string; views: number; cartAdds: number; orders: number; revenueMinor: number };
type Statistics = { days: number; listings: Listing[]; daily: Day[] };

const number = new Intl.NumberFormat("sq-AL");
const percent = (part: number, whole: number) => whole > 0 ? `${(Math.round((part / whole) * 1000) / 10).toLocaleString("sq-AL")}%` : "–";
const dayLabel = (day: string) => new Date(`${day}T00:00:00Z`).toLocaleDateString("sq-AL", { day: "numeric", month: "short", timeZone: "UTC" });

/** A clean top for the axis: 5, 10, 20, 50, 100, … at or above the largest value. */
function niceMax(value: number) {
  if (value <= 5) return 5;
  const power = 10 ** Math.floor(Math.log10(value));
  return [1, 2, 5, 10].map((step) => step * power).find((candidate) => candidate >= value) ?? 10 * power;
}

/**
 * Views, add-to-cart clicks, paid orders and sales per listing over the last
 * 7 or 30 days, so a seller sees which listings are found, which convince,
 * and which are looked at but not bought.
 */
export function SellerStatistics() {
  const [days, setDays] = useState<7 | 30>(30);
  const [statistics, setStatistics] = useState<Statistics | null>(null);
  const [error, setError] = useState("");
  const [hovered, setHovered] = useState<number | null>(null);

  useEffect(() => {
    let active = true;
    fetch(`/api/seller/analytics?days=${days}`, { cache: "no-store" })
      .then(async (response) => {
        const body = await response.json().catch(() => null) as Statistics | null;
        if (!response.ok || !body || !Array.isArray(body.listings) || !Array.isArray(body.daily)) throw new Error();
        if (active) { setStatistics(body); setError(""); }
      })
      .catch(() => { if (active) setError("Statistikat nuk u ngarkuan."); });
    return () => { active = false; };
  }, [days]);

  const totals = (statistics?.listings ?? []).reduce((sum, listing) => ({
    views: sum.views + listing.views,
    cartAdds: sum.cartAdds + listing.cartAdds,
    orders: sum.orders + listing.orders,
    revenueMinor: sum.revenueMinor + listing.revenueMinor,
  }), { views: 0, cartAdds: 0, orders: 0, revenueMinor: 0 });
  const daily = statistics?.daily ?? [];
  const top = niceMax(Math.max(0, ...daily.map((day) => day.views)));
  const active = hovered === null ? null : daily[hovered];

  return <section className="seller-management" aria-labelledby="seller-statistics-heading">
    <div className={styles.header}>
      <h2 id="seller-statistics-heading">Statistikat</h2>
      <div className={styles.period} role="group" aria-label="Periudha">
        {([7, 30] as const).map((option) => (
          <button key={option} type="button" aria-pressed={days === option} className={styles.periodButton}
            onClick={() => setDays(option)}>{option} ditët e fundit</button>
        ))}
      </div>
    </div>
    {error && <p className="form-error" role="alert">{error}</p>}
    {statistics && <>
      <dl className={styles.tiles}>
        <div><dt>Shikime</dt><dd>{number.format(totals.views)}</dd></div>
        <div><dt>Shtime në shportë</dt><dd>{number.format(totals.cartAdds)}</dd></div>
        <div><dt>Porosi të paguara</dt><dd>{number.format(totals.orders)}</dd></div>
        <div><dt>Shitjet (me TVSH)</dt><dd>{formatPrice(totals.revenueMinor, "EUR")}</dd></div>
        <div><dt>Konvertimi</dt><dd>{percent(totals.orders, totals.views)}</dd></div>
      </dl>

      <figure className={styles.chart}>
        <figcaption className={styles.chartTitle}>Shikime në ditë</figcaption>
        <div className={styles.plot}>
          <div className={styles.axis} aria-hidden="true">
            <span>{number.format(top)}</span>
            <span>0</span>
          </div>
          <div className={styles.columns} onPointerLeave={() => setHovered(null)} aria-hidden="true">
            {daily.map((day, index) => (
              <div key={day.day} className={styles.column} onPointerEnter={() => setHovered(index)}>
                <div className={styles.bar} data-active={hovered === index || undefined}
                  style={{ height: day.views ? `max(2px, ${(day.views / top) * 100}%)` : 0 }} />
              </div>
            ))}
            {active && hovered !== null && (
              <div className={styles.tooltip} style={{ left: `${((hovered + 0.5) / daily.length) * 100}%` }}>
                <strong>{dayLabel(active.day)}</strong>
                <span>{number.format(active.views)} shikime</span>
                <span>{number.format(active.cartAdds)} në shportë</span>
                <span>{number.format(active.orders)} porosi · {formatPrice(active.revenueMinor, "EUR")}</span>
              </div>
            )}
          </div>
        </div>
        <div className={styles.dates} aria-hidden="true">
          <span>{daily[0] && dayLabel(daily[0].day)}</span>
          <span>{daily.at(-1) && dayLabel(daily.at(-1)!.day)}</span>
        </div>
        <table className="sr-only">
          <caption>Shikime, shtime në shportë dhe porosi për çdo ditë</caption>
          <thead><tr><th scope="col">Dita</th><th scope="col">Shikime</th><th scope="col">Në shportë</th><th scope="col">Porosi</th></tr></thead>
          <tbody>{daily.map((day) => <tr key={day.day}><th scope="row">{dayLabel(day.day)}</th><td>{day.views}</td><td>{day.cartAdds}</td><td>{day.orders}</td></tr>)}</tbody>
        </table>
      </figure>

      {statistics.listings.length === 0
        ? <p className="seller-listings-empty">Statistikat shfaqen pasi listimet të publikohen dhe blerësit t’i shohin.</p>
        : <div className={styles.tableWrap}>
          <table className={styles.table}>
            <caption className="sr-only">Statistikat sipas listimit, {days} ditët e fundit</caption>
            <thead><tr>
              <th scope="col">Listimi</th><th scope="col">Shikime</th><th scope="col">Në shportë</th>
              <th scope="col">Porosi</th><th scope="col">Copë</th><th scope="col">Shitjet</th><th scope="col">Konvertimi</th>
            </tr></thead>
            <tbody>{statistics.listings.map((listing) => <tr key={listing.productId}>
              <th scope="row"><Link href={`/products/${encodeURIComponent(listing.productId)}`}>{listing.name || listing.productId}</Link></th>
              <td>{number.format(listing.views)}</td>
              <td>{number.format(listing.cartAdds)}</td>
              <td>{number.format(listing.orders)}</td>
              <td>{number.format(listing.units)}</td>
              <td>{formatPrice(listing.revenueMinor, "EUR")}</td>
              <td>{percent(listing.orders, listing.views)}</td>
            </tr>)}</tbody>
          </table>
        </div>}
      <p className={styles.note}>
        Një shikim ose shtim në shportë numërohet një herë për çdo vizitë. Shitjet përfshijnë TVSH-në, pas zbritjeve, nga porositë e paguara
        (me para në dorë: pas dorëzimit). Të dhënat ruhen 30 ditë.
      </p>
    </>}
  </section>;
}
