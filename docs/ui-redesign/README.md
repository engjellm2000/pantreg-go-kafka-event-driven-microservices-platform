# Storefront redesign

Before/after screenshots of the storefront (`web/`) at desktop (1440px) and mobile (390px, touch emulation) widths.
`before/` is the previous "parchment and leather" theme; `after/` is the redesign.

Regenerate them against a running Compose stack:

```powershell
cd web
$env:SHOTS_SIGN_IN = "1"   # registers a disposable customer so /account renders (needs IDENTITY_DEV_EXPOSE_TOKENS=true)
node scripts/ui-screenshots.mjs ..\docs\ui-redesign\after http://localhost:3000
```

`SHOTS_SIGN_IN=admin` also grants the local ADMIN role (same method as `tests/compose-smoke.ps1`), enrolls TOTP and approves the account as a seller, for the seller and admin screens. Set `SHOTS_PAGES=name=/path,...` to choose pages.

## Design system

| Area | Choice |
| --- | --- |
| Styling | Plain CSS, no framework. Each component has a CSS Module beside it (`product-card.tsx` → `product-card.module.css`). Design tokens are custom properties in `web/app/tokens.css`; the reset, page base and two global helpers (`sr-only`, `container-page`) are in `web/app/globals.css`. Cascade layers keep overrides predictable: `base`, `components`, `ui` (shared components), `utilities`; page modules are unlayered, so a class a page passes to a shared component wins. |
| Typography | Inter Variable, self-hosted from `web/public/fonts/` (Latin and Latin Extended, with the OFL licence). Body text is 15px, and prices use tabular numbers. |
| Colour | Navy `brand-*` for trust and primary actions. Orange `cta-*` only for "Shto në shportë", checkout and deals. Green `success-*` for stock and delivery. Slate neutrals. Text and button colours meet WCAG AA contrast. |
| Components | `web/components/ui/`: Button and ButtonLink, Badge, Card, Field, Input, NativeSelect, Textarea, Alert, EmptyState, Skeleton, Stat, PageHeader, a Sheet (native `<dialog>`) and RatingStars. Variants come from our own `variants()` and `cn()` in `web/lib/cn.ts`. |
| Shared commerce pieces | `product-card.tsx` (card, price line, discount, delivery estimate), `home-carousel.tsx` (CSS scroll-snap shelves), `checkout-steps.tsx`, `mobile-menu.tsx` (Sheet plus `<details>` departments) and `category-navigation.tsx` (mega menu). |
| Legacy screens | Account panels, order detail, seller, admin and the landing editor keep their semantic class names. `web/app/components.css` styles those classes from the same tokens. |
| Icons | `web/components/icons.tsx`: SVG components drawn from Lucide (ISC notice kept). Decorative icons are `aria-hidden`, and icon-only buttons carry Albanian `aria-label`s. |
| Feedback | Our own toasts (`web/components/toast.tsx`), for example "U shtua në shportë", announced through text-only live regions. |

Trust signals only show facts the platform enforces:
- per-seller shipping (`PRICING_SHIPPING_FEE_MINOR` and the free-shipping threshold, mirrored in `web/app/delivery.ts`);
- VAT-inclusive prices;
- COD or Raiffeisen card payment;
- returns requested from the order page;
- reviews limited to verified purchases.

The UI does not show a returns window, because the platform defines none.
