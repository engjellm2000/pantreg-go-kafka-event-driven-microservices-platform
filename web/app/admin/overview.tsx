"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { ArrowRight } from "@/components/icons";
import { PageHeader, Skeleton } from "@/components/ui/primitives";
import { formatPrice } from "../format-price";
import { useAdminCounts } from "./admin-shell";
import type { Section } from "./staff";
import styles from "./overview.module.css";

type Period = { count: number; totalMinor: number; paidCount: number };
type Summary = { today: Period; last7Days: Period; currency: string };

function waitingText(count: number | "50+") {
  if (count === 0) return "Asgjë në pritje";
  if (count === "50+") return "Më shumë se 50 në pritje";
  return count === 1 ? "1 në pritje" : `${count} në pritje`;
}

/** Today's work at a glance: each queue the role works, and recent orders. */
export function Overview({ displayName, queues, showOrders }: { displayName: string; queues: Section[]; showOrders: boolean }) {
  const counts = useAdminCounts();
  const [summary, setSummary] = useState<Summary | null>(null);
  const [summaryFailed, setSummaryFailed] = useState(false);

  useEffect(() => {
    if (!showOrders) return;
    const controller = new AbortController();
    fetch("/api/admin/orders/summary", { cache: "no-store", signal: controller.signal })
      .then(async (response) => {
        if (!response.ok) throw new Error("summary");
        setSummary(await response.json() as Summary);
      })
      .catch(() => { if (!controller.signal.aborted) setSummaryFailed(true); });
    return () => controller.abort();
  }, [showOrders]);

  const period = (label: string, value?: Period) => (
    <div className={styles.tile}>
      <p className={styles.tileLabel}>{label}</p>
      {value ? (
        <>
          <p className={styles.tileValue}>{value.count === 1 ? "1 porosi" : `${value.count} porosi`}</p>
          <p className={styles.tileHint}>
            {formatPrice(value.totalMinor, summary?.currency ?? "EUR")} · {value.paidCount} të paguara
          </p>
        </>
      ) : summaryFailed ? (
        <p className={styles.tileHint}>Nuk u ngarkua. Rifresko faqen.</p>
      ) : (
        <Skeleton className={styles.tileSkeleton} />
      )}
    </div>
  );

  return (
    <div className={styles.overview}>
      <PageHeader
        eyebrow="Përmbledhja"
        title={`Mirë se erdhe, ${displayName}`}
        description="Çfarë pret për ty sot, sipas detyrave të rolit tënd."
      />
      {showOrders && (
        <section aria-labelledby="overview-orders" className={styles.block}>
          <h2 id="overview-orders" className={styles.blockTitle}>Porositë</h2>
          <div className={styles.tiles}>
            {period("Sot", summary?.today)}
            {period("7 ditët e fundit", summary?.last7Days)}
            <Link href="/admin/orders" className={`${styles.tile} ${styles.tileLink}`}>
              <p className={styles.tileLabel}>Kërko porosi</p>
              <p className={styles.tileHint}>Sipas numrit, emailit ose telefonit</p>
              <ArrowRight aria-hidden="true" className={styles.arrow} />
            </Link>
          </div>
        </section>
      )}
      {queues.length > 0 && (
        <section aria-labelledby="overview-queues" className={styles.block}>
          <h2 id="overview-queues" className={styles.blockTitle}>Në pritje</h2>
          <div className={styles.tiles}>
            {queues.map((section) => {
              const count = section.countKey ? counts?.[section.countKey] : undefined;
              return (
                <Link key={section.slug} href={section.href} className={`${styles.tile} ${styles.tileLink}`}
                  data-waiting={count !== undefined && count !== 0 ? "" : undefined}>
                  <p className={styles.tileLabel}>{section.label}</p>
                  {counts === null ? (
                    <Skeleton className={styles.tileSkeleton} />
                  ) : count === undefined ? (
                    <p className={styles.tileHint}>Numri nuk u ngarkua</p>
                  ) : (
                    <>
                      <p className={styles.tileValue}>{count}</p>
                      <p className={styles.tileHint}>{waitingText(count)}</p>
                    </>
                  )}
                  <ArrowRight aria-hidden="true" className={styles.arrow} />
                </Link>
              );
            })}
          </div>
        </section>
      )}
    </div>
  );
}
