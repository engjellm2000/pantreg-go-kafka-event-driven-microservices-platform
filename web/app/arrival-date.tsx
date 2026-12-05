"use client";

import { useSyncExternalStore } from "react";
import { arrivalWindow, businessDaysLabel, type DeliveryDays } from "./delivery-estimate";

const subscribe = () => () => {};

/**
 * "e martë 8 – e enjte 10 dhjetor". Worked out in the browser: product pages
 * are cached, and a date rendered on the server could be a day old. The
 * server (and the first paint) shows the same estimate as "për 2–4 ditë pune".
 */
export default function ArrivalDate({ days }: { days: DeliveryDays }) {
  return useSyncExternalStore(
    subscribe,
    () => arrivalWindow(days),
    () => `për ${businessDaysLabel(days)}`,
  );
}
