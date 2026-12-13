import { cache } from "react";
import { headers } from "next/headers";
import { notFound } from "next/navigation";
import { allowed, gateFrom, type Permission, type StaffGate } from "./staff";

/** Who is asking for the console. Asked once per request, however many layouts and pages need it. */
export const getStaffSession = cache(async (): Promise<StaffGate> => {
  const cookie = (await headers()).get("cookie") ?? "";
  if (!cookie) return { state: "anonymous" };
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const response = await fetch(`${gateway}/v1/auth/me`, {
      headers: { cookie },
      cache: "no-store",
      signal: AbortSignal.timeout(5_000),
    });
    return gateFrom(response.status, response.ok ? await response.json().catch(() => null) : null);
  } catch {
    return { state: "unavailable" };
  }
});

/** The staff session, or this route's 404 for anyone whose role lacks the permission. */
export async function requirePermission(permission: Permission): Promise<Extract<StaffGate, { state: "staff" }>> {
  const gate = await getStaffSession();
  if (gate.state !== "staff" || !allowed(gate.role, permission)) notFound();
  return gate;
}

/** A console read from the gateway with the visitor's session: the status, and the JSON body when it succeeded. */
export async function adminGet<T>(path: string): Promise<{ status: number; body: T | null }> {
  const cookie = (await headers()).get("cookie") ?? "";
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const response = await fetch(`${gateway}${path}`, { headers: { cookie }, cache: "no-store", signal: AbortSignal.timeout(10_000) });
    return { status: response.status, body: response.ok ? ((await response.json().catch(() => null)) as T | null) : null };
  } catch {
    return { status: 503, body: null };
  }
}
