import { safeProductImageUrls } from "./product-images";

export type MerchantProfile = {
  id: string;
  storeName: string;
  profileImageUrl?: string;
};

const directoryRequestTimeoutMs = 3_000;

function isMerchantProfile(value: unknown): value is MerchantProfile {
  if (!value || typeof value !== "object") return false;
  const merchant = value as Record<string, unknown>;
  return typeof merchant.id === "string" &&
    typeof merchant.storeName === "string" &&
    (merchant.profileImageUrl === undefined || typeof merchant.profileImageUrl === "string");
}

export async function getMerchantDirectory(): Promise<{
  merchants: MerchantProfile[];
  unavailable: boolean;
}> {
  const gateway = process.env.COMMERCE_GATEWAY_URL ?? "http://localhost:8080";
  try {
    const response = await fetch(`${gateway}/v1/seller/directory`, {
      next: { revalidate: 60 },
      signal: AbortSignal.timeout(directoryRequestTimeoutMs),
    });
    if (!response.ok) {
      console.warn("Could not load approved seller directory", response.status);
      return { merchants: [], unavailable: true };
    }

    const result: unknown = await response.json();
    if (!Array.isArray(result) || !result.every(isMerchantProfile)) {
      console.warn("Seller service returned an invalid merchant directory");
      return { merchants: [], unavailable: true };
    }

    return {
      merchants: result.map((merchant) => ({
        ...merchant,
        profileImageUrl: safeProductImageUrls([merchant.profileImageUrl])[0],
      })),
      unavailable: false,
    };
  } catch (error) {
    console.warn("Could not load approved seller directory", error);
    return { merchants: [], unavailable: true };
  }
}
