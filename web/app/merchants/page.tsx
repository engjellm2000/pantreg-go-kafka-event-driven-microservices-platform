import type { Metadata } from "next";
import Link from "next/link";
import { connection } from "next/server";
import { BadgeCheck, ChevronRight, Store } from "@/components/icons";
import { ButtonLink } from "@/components/ui/button";
import { Alert, EmptyState } from "@/components/ui/primitives";
import MerchantAvatar from "../merchant-avatar";
import { getMerchantDirectory } from "../merchant-directory";
import styles from "./page.module.css";

export const metadata: Metadata = {
  title: "Dyqanet",
  description: "Njihu me dyqanet e miratuara në ShopClass dhe shfleto produktet e secilit.",
};

export default async function MerchantsPage() {
  await connection();
  const { merchants, unavailable } = await getMerchantDirectory();

  return (
    <main className={`${styles.page} container-page`}>
      <nav aria-label="Gjurma e navigimit" className={styles.breadcrumbs}>
        <ol className={styles.crumbs}>
          <li><Link href="/" className={styles.crumbLink}>Kryefaqja</Link></li>
          <li aria-hidden="true"><ChevronRight className={styles.crumbIcon} /></li>
          <li aria-current="page">Dyqanet</li>
        </ol>
      </nav>
      <section className={styles.header} aria-labelledby="merchant-directory-title">
        <div>
          <h1 id="merchant-directory-title" className={styles.title}>Dyqanet në ShopClass</h1>
          <p className={styles.intro}>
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
        <ul className={styles.grid} aria-label="Dyqanet e miratuara">
          {merchants.map((merchant) => (
            <li key={merchant.id}>
              <Link
                className={`${styles.card} group`}
                href={`/merchants/${encodeURIComponent(merchant.id)}`}
                aria-label={`Shfleto produktet e ${merchant.storeName}`}
              >
                <span className={styles.avatar}>
                  <MerchantAvatar name={merchant.storeName} imageUrl={merchant.profileImageUrl} decorative />
                </span>
                <span className={styles.name}>
                  <span className={styles.nameText}>{merchant.storeName}</span>
                  <BadgeCheck className={styles.verifiedIcon} aria-hidden="true" />
                </span>
                <span className={styles.more}>
                  Shiko produktet <ChevronRight className={styles.moreIcon} aria-hidden="true" />
                </span>
              </Link>
            </li>
          ))}
        </ul>
      ) : (
        <div className={styles.emptyBox}>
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
