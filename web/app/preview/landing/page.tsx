import "../../admin-styles.css";
import type { Metadata } from "next";
import { headers } from "next/headers";
import HomePage from "../../home-page";

export const metadata: Metadata = {
  title: "Pamje paraprake e faqes kryesore",
  robots: { index: false, follow: false },
};

// Admin draft preview: reads the administrator's session cookie, so it renders
// per request and is never cached (the public home is, see storefront-home).
export default async function LandingPreviewPage() {
  const cookie = (await headers()).get("cookie") ?? "";
  return <HomePage previewDraft cookie={cookie} />;
}
