import type { Metadata } from "next";
import Link from "next/link";
import { connection } from "next/server";
import { BadgeCheck, ChevronRight, Store } from "@/components/icons";
import { ButtonLink } from "@/components/ui/button";
import { Alert, EmptyState } from "@/components/ui/primitives";
import MerchantAvatar from "../merchant-avatar";
import { getMerchantDirectory } from "../merchant-directory";

export const metadata: Metadata = {
  title: "Dyqanet",
  description: "Njihu me dyqanet e miratuara në ShopClass dhe shfleto produktet e secilit.",
};

export default async function MerchantsPage() {
  await connection();
  const { merchants, unavailable } = await getMerchantDirectory();

  return (
    <main className="container-page pb-6 pt-4 sm:pt-6">
      <nav aria-label="Gjurma e navigimit" className="mb-3 text-[13px] text-muted">
        <ol className="flex items-center gap-1">
          <li><Link href="/" className="hover:text-brand-700 hover:underline">Kryefaqja</Link></li>
          <li aria-hidden="true"><ChevronRight className="size-3.5" /></li>
          <li aria-current="page">Dyqanet</li>
        </ol>
      </nav>
      <section className="mb-6 flex flex-wrap items-end justify-between gap-4" aria-labelledby="merchant-directory-title">
        <div>
          <h1 id="merchant-directory-title" className="text-2xl font-bold tracking-tight text-ink sm:text-[28px]">Dyqanet në ShopClass</h1>
          <p className="mt-1 max-w-2xl text-[14.5px] text-muted">
            Çdo dyqan partner shqyrtohet dhe miratohet nga ekipi ynë para se të shesë. Hap një dyqan për të parë listimet e tij.
          </p>
        </div>
        <ButtonLink href="/seller" variant="primary">
          <Store aria-hidden="true" /> Bëhu shitës
        </ButtonLink>
      </section>

      {unavailable ? (
        <Alert tone="warning" role="status">Lista e dyqaneve nuk mund të ngarkohet tani. Provo përsëri pas pak.</Alert>
      ) : merchants.length > 0 ? (
        <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-4 lg:grid-cols-4 xl:grid-cols-5" aria-label="Dyqanet e miratuara">
          {merchants.map((merchant) => (
            <li key={merchant.id}>
              <Link
                className="group flex h-full flex-col items-center gap-3 rounded-lg border border-line bg-surface p-5 text-center hover:border-brand-200 hover:shadow-raised"
                href={`/merchants/${encodeURIComponent(merchant.id)}`}
                aria-label={`Shfleto produktet e ${merchant.storeName}`}
              >
                <span className="relative size-20 overflow-hidden rounded-full border border-line bg-canvas">
                  <MerchantAvatar name={merchant.storeName} imageUrl={merchant.profileImageUrl} decorative />
                </span>
                <span className="flex items-center gap-1 text-[15px] font-semibold text-ink">
                  <span className="line-clamp-1">{merchant.storeName}</span>
                  <BadgeCheck className="size-4 shrink-0 text-brand-600" aria-hidden="true" />
                </span>
                <span className="mt-auto inline-flex items-center gap-0.5 text-[13px] font-semibold text-brand-700 group-hover:underline">
                  Shiko produktet <ChevronRight className="size-4" aria-hidden="true" />
                </span>
              </Link>
            </li>
          ))}
        </ul>
      ) : (
        <div className="rounded-lg border border-line bg-surface">
          <EmptyState
            icon={<Store aria-hidden="true" />}
            title="Dyqanet e reja po përgatiten"
            description="Kur shitësit të miratohen, profilet e tyre do të shfaqen këtu."
            action={<ButtonLink href="/seller" variant="secondary">Apliko për dyqanin tënd</ButtonLink>}
          />
        </div>
      )}
    </main>
  );
}
