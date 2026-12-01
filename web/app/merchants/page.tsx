import type { Metadata } from "next";
import Link from "next/link";
import { connection } from "next/server";
import MerchantAvatar from "../merchant-avatar";
import { getMerchantDirectory } from "../merchant-directory";

export const metadata: Metadata = {
  title: "Shitësit",
  description: "Njihu me dyqanet e miratuara në ShopClass dhe shfleto produktet e secilit.",
};

const directionContract = `<!--
THESIS: ShopClass makes approved partner stores easy to recognize and browse, without confusing a product photograph for a merchant identity.
OWN-WORLD: Parchment and linen ground; espresso names, oxblood actions, and diamond-cut store portraits edged in aged brass.
STORY: Shoppers discover approved merchants, recognize each store profile, and open that merchant's filtered product listings.
FIRST VIEWPORT: A concise page title and explanation lead directly into a responsive field of diamond-shaped merchant portraits, store names, and browse links.
FORM: Structure 3 of seven grounded merchant-directory forms (seed a129c7cf); an indexed showroom of store profiles, with the merchant portrait as the entry point rather than a generic seller-card wall.
-->`;

export default async function MerchantsPage() {
  await connection();
  const { merchants, unavailable } = await getMerchantDirectory();

  return (
    <main className="merchant-directory-page">
      <template dangerouslySetInnerHTML={{ __html: directionContract }} />
      <section className="merchant-directory-intro" aria-labelledby="merchant-directory-title">
        <div>
          <h1 id="merchant-directory-title">Njihu me shitësit.</h1>
          <p>Dyqanet e miratuara në ShopClass, secili me profilin dhe listimet e veta.</p>
        </div>
        <Link className="button" href="/seller">
          Bëhu shitës <span aria-hidden="true">→</span>
        </Link>
      </section>

      {unavailable ? (
        <p className="merchant-directory-notice" role="status">
          Lista e shitësve nuk mund të ngarkohet tani. Provo përsëri pas pak.
        </p>
      ) : merchants.length > 0 ? (
        <ul className="merchant-directory-grid" aria-label="Shitësit e miratuar">
          {merchants.map((merchant) => (
            <li key={merchant.id}>
              <Link
                className="merchant-directory-card"
                href={`/merchants/${encodeURIComponent(merchant.id)}`}
                aria-label={`Shfleto produktet e ${merchant.storeName}`}
              >
                <MerchantAvatar name={merchant.storeName} imageUrl={merchant.profileImageUrl} decorative />
                <strong>{merchant.storeName}</strong>
                <span>Shfleto produktet <span aria-hidden="true">→</span></span>
              </Link>
            </li>
          ))}
        </ul>
      ) : (
        <div className="merchant-directory-empty">
          <h2>Dyqanet e reja po përgatiten.</h2>
          <p>Kur shitësit të miratohen, profilet e tyre do të shfaqen këtu.</p>
          <Link className="hero-text-link" href="/seller">Apliko për dyqanin tënd</Link>
        </div>
      )}
    </main>
  );
}
