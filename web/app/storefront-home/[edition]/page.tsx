import { notFound } from "next/navigation";
import HomePage from "../../home-page";

// The public home page ("/" is rewritten here in next.config.mjs). A dynamic
// segment with no build-time params makes it on-demand ISR: rendered on the
// first request, served from cache, regenerated in the background at most
// once a minute. Rendering was the storefront's CPU bottleneck, and the
// catalog data behind the page is already cached for 60 s, so caching the
// page does not make it staler. Publishing a homepage revalidates it at once.
export const revalidate = 60;

export async function generateStaticParams() {
  return [];
}

export default async function StorefrontHome({ params }: { params: Promise<{ edition: string }> }) {
  if ((await params).edition !== "current") notFound();
  return <HomePage />;
}
