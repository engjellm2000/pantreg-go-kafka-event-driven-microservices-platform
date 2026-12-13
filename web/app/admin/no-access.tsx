import { ShieldAlert, ShieldCheck, RefreshCw } from "@/components/icons";
import { ButtonLink } from "@/components/ui/button";
import { EmptyState } from "@/components/ui/primitives";
import styles from "./admin-shell.module.css";

/** Shown instead of the console to signed-in people who cannot use it yet. */
export function NoAccess({ mfa = false, unavailable = false }: { mfa?: boolean; unavailable?: boolean }) {
  if (unavailable) {
    return (
      <main className={styles.noAccess}>
        <EmptyState
          as="h1"
          icon={<RefreshCw aria-hidden="true" />}
          title="Paneli nuk u ngarkua"
          description="Nuk arritëm të verifikojmë llogarinë tënde. Provo përsëri pas pak."
          action={<ButtonLink href="/admin" variant="primary">Provo përsëri</ButtonLink>}
        />
      </main>
    );
  }
  if (mfa) {
    return (
      <main className={styles.noAccess}>
        <EmptyState
          as="h1"
          icon={<ShieldCheck aria-hidden="true" />}
          title="Aktivizo verifikimin me dy hapa"
          description="Llogaritë e stafit hapin panelin vetëm me verifikim me dy hapa. Aktivizoje te Siguria, pastaj kthehu këtu."
          action={<ButtonLink href="/account#siguria" variant="primary">Hap Sigurinë</ButtonLink>}
        />
      </main>
    );
  }
  return (
    <main className={styles.noAccess}>
      <EmptyState
        as="h1"
        icon={<ShieldAlert aria-hidden="true" />}
        title="Kjo faqe është vetëm për stafin"
        description="Llogaria me të cilën je futur nuk ka qasje në panelin e administrimit. Nëse duhet ta kesh, kërkoja një administratori."
        action={<ButtonLink href="/">Kthehu te dyqani</ButtonLink>}
      />
    </main>
  );
}
