"use client";

import { useEffect, useState } from "react";
import { TicketPercent } from "@/components/icons";
import { formatPrice } from "./format-price";
import styles from "./my-coupons.module.css";

export type PersonalCoupon = { code: string; amountMinor: number; currency: string; minSubtotalMinor: number; endsAt: string };

/** The signed-in customer's usable personal coupons; [] for guests or on errors. */
export function usePersonalCoupons(enabled = true): PersonalCoupon[] {
  const [coupons, setCoupons] = useState<PersonalCoupon[]>([]);
  useEffect(() => {
    if (!enabled) return;
    let active = true;
    fetch("/api/coupons/mine", { cache: "no-store" })
      .then(async (response) => response.ok ? (await response.json() as { items?: PersonalCoupon[] }).items ?? [] : [])
      .then((items) => { if (active) setCoupons(items); })
      .catch(() => {});
    return () => { active = false; };
  }, [enabled]);
  return coupons;
}

const dateFormat = new Intl.DateTimeFormat("sq-AL", { day: "2-digit", month: "2-digit", year: "numeric", timeZone: "Europe/Belgrade" });

export function couponSummary(coupon: PersonalCoupon): string {
  return `${formatPrice(coupon.amountMinor, coupon.currency)} zbritje për porosinë e parë prej ${formatPrice(coupon.minSubtotalMinor, coupon.currency)} e lart, deri më ${dateFormat.format(new Date(coupon.endsAt))}`;
}

/** Account page banner: the first-order coupon, in case its email got lost. */
export default function MyCouponsBanner() {
  const coupons = usePersonalCoupons();
  if (!coupons.length) return null;
  return (
    <div className={styles.banner} role="note">
      {coupons.map((coupon) => (
        <p key={coupon.code} className={styles.line}>
          <TicketPercent className={styles.icon} aria-hidden="true" />
          <span>Ke {couponSummary(coupon)}. Kodi: <strong className={styles.code}>{coupon.code}</strong></span>
        </p>
      ))}
    </div>
  );
}
