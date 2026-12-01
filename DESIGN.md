---
name: ShopClass
description: Albanian-first marketplace with the warmth and restraint of well-kept leather goods.
colors:
  primary: "#37271f"
  primary-deep: "#261a15"
  ink-soft: "#5b483b"
  saddle: "#795237"
  saddle-light: "#b58b61"
  saddle-pale: "#e8dac7"
  olive: "#62684c"
  olive-deep: "#424833"
  olive-light: "#9da180"
  olive-pale: "#e6e5d7"
  oxblood: "#743941"
  oxblood-light: "#d7b6ac"
  oxblood-pale: "#f0dfda"
  parchment: "#f3eddf"
  parchment-muted: "#dbcbb5"
  linen: "#e9dfd0"
  leather-light: "#dcc9b0"
  warm-white: "#fffaf1"
  aged-brass: "#a7834e"
  brass-light: "#e0cb9f"
  brass-pale: "#eadfc5"
  line: "#d8caba"
  muted: "#6a594b"
  danger: "#842f36"
  field-outline: "#aa9680"
  notice-line: "#d4c199"
  notice-surface: "#f2e8d8"
  notice-ink: "#624c32"
  success-surface: "#e4e6d9"
  success-ink: "#4d5940"
  error-surface: "#f0dfda"
typography:
  display:
    fontFamily: '"Segoe UI", "Aptos", Arial, sans-serif'
    fontSize: "clamp(48px, 6.1vw, 80px)"
    fontWeight: 780
    lineHeight: 0.99
    letterSpacing: "-0.075em"
  headline:
    fontFamily: '"Segoe UI", "Aptos", Arial, sans-serif'
    fontSize: "clamp(32px, 4vw, 49px)"
    fontWeight: 760
    lineHeight: 1.02
    letterSpacing: "-0.06em"
  title:
    fontFamily: '"Segoe UI", "Aptos", Arial, sans-serif'
    fontSize: "17px"
    fontWeight: 750
    lineHeight: 1.3
    letterSpacing: "-0.025em"
  body:
    fontFamily: '"Segoe UI", "Aptos", Arial, sans-serif'
    fontSize: "16px"
    fontWeight: 400
  label:
    fontFamily: '"Segoe UI", "Aptos", Arial, sans-serif'
    fontSize: "11px"
    fontWeight: 700
rounded:
  action: "4px 15px 4px 15px"
  field: "4px 11px 4px 11px"
components:
  button-primary:
    backgroundColor: "{colors.primary}"
    textColor: "{colors.warm-white}"
    rounded: "{rounded.action}"
    padding: "0 18px"
    height: "48px"
  button-primary-hover:
    backgroundColor: "{colors.primary-deep}"
    textColor: "{colors.warm-white}"
    rounded: "{rounded.action}"
  button-secondary:
    backgroundColor: "{colors.warm-white}"
    textColor: "{colors.primary}"
    rounded: "{rounded.action}"
    padding: "0 18px"
    height: "48px"
---

# Design System: ShopClass

## Overview

**Creative North Star: "The Leather Ledger"**

ShopClass is a clear Albanian marketplace with the warmth and restraint of well-kept leather goods, not a generic mint commerce template. Parchment, saddle leather, espresso, olive, oxblood, and aged brass carry across every storefront and account surface.

Customers browse verified listings and see seller and price, while the same calm hierarchy supports checkout, order tracking, sellers, and administrators. The first viewport is a quiet parchment header with an espresso-and-oxblood headline and catalog action at left, beside two live listings on a tonal leather stage at right.

Use the same visual language across customer, seller, and administrator tasks; let hierarchy and density change with the task rather than introducing a separate brand. Product information remains grounded in catalog data. Existing abstract category artwork is illustrative, not product photography.

**Key Characteristics:**
- Parchment, leather, espresso, olive, oxblood, and aged-brass surfaces.
- Asymmetric corners and open, lightly framed product surfaces.
- Albanian-first copy, clear payment states, and visible keyboard focus.

## Colors

The palette uses warm old-money leather tones: parchment, saddle, espresso, olive, oxblood, and aged brass, with light surfaces and clear commerce states.

### Primary
- **Espresso** (`{colors.primary}`): Primary actions, the brand mark, cart control, and strong anchors.
- **Espresso Shade** (`{colors.primary-deep}`): Pressed or hovered primary actions, the announcement strip, and dark callout surfaces.
- **Espresso Soft** (`{colors.ink-soft}`): Navigation and supporting text.

### Secondary
- **Saddle Leather** (`{colors.saddle}`): Warm artwork ink and leather-category emphasis.
- **Olive** (`{colors.olive}`): Technology and secondary botanical accents, selected-category surfaces, and status detail.
- **Oxblood** (`{colors.oxblood}`): Editorial emphasis for headline spans, mode categories, links, and restrained hover color.
- **Aged Brass** (`{colors.aged-brass}`): Focus outline and small decorative accents; keep it distinct from primary actions.

### Tertiary
- **Saddle Pale** (`{colors.saddle-pale}`): Warm product-artwork stage.
- **Olive Pale** (`{colors.olive-pale}`): Olive category and selected payment surfaces.
- **Oxblood Pale** (`{colors.oxblood-pale}`): Oxblood category, error, and warm supporting surfaces.
- **Brass Light** (`{colors.brass-light}`): Cart counters and light brass callouts.
- **Brass Pale** (`{colors.brass-pale}`): Own-merchant and secondary brass surfaces.

### Neutral
- **Espresso Ink** (`{colors.primary}`): Main text.
- **Muted Leather** (`{colors.muted}`): Secondary labels and metadata.
- **Parchment** (`{colors.parchment}`): Global page and quiet-header background.
- **Parchment Muted** (`{colors.parchment-muted}`): Muted copy on dark espresso surfaces.
- **Linen** (`{colors.linen}`): Summary panels and secondary content surfaces.
- **Light Leather** (`{colors.leather-light}`): Hero artwork stage and raised tonal areas.
- **Warm White** (`{colors.warm-white}`): Inputs and selected card surfaces.
- **Divider Leather** (`{colors.line}`): Borders and separators.
- **Field Outline** (`{colors.field-outline}`): Form field borders.
- **Deep Red** (`{colors.danger}`): Destructive and error states.

### Named Rules
**The Leather-World Rule.** Espresso carries primary action and brand authority; oxblood is editorial emphasis, never a competing fill.

**The Shared-Role Rule.** The same parchment, espresso, olive, oxblood, brass, and status roles apply to storefront, account, seller, and administration surfaces.

## Typography

**Display Font:** Segoe UI (with Aptos, Arial, and sans-serif fallbacks)  
**Body Font:** Segoe UI (with Aptos, Arial, and sans-serif fallbacks)  
**Label/Mono Font:** No separate label or mono family; labels use the UI stack.

**Character:** A sturdy, contemporary sans-serif keeps product names and operational data legible. Tight, heavy display headings provide personality without resorting to a separate decorative typeface.

### Hierarchy
- **Display** (weight 780, `clamp(48px, 6.1vw, 80px)`, line-height 0.99): Homepage hero headline.
- **Headline** (weight 760, `clamp(32px, 4vw, 49px)`, line-height 1.02): Major storefront section headings.
- **Title** (weight 750–760, 17–22px): Product, summary, and task-section titles.
- **Body** (weight 400, 16px browser default): Explanatory and form copy; keep paragraphs easy to scan.
- **Label** (weight 700, 11–12px): Compact metadata, field labels, and utility copy.

### Named Rules
**The Tight-Headline Rule.** Keep display headings compact and strongly weighted; use relaxed body copy for explanations.

## Layout

The storefront uses a centered content frame capped at 1300px, with desktop gutters of 28px and mobile gutters of 16px. The homepage hero is a two-column composition on wide screens and stacks on narrow screens. Product cards use a three-column grid, reducing to two columns below 640px and one column below 420px. Navigation collapses to a native disclosure menu below 900px.

Cart and checkout use a content-plus-summary split on desktop and collapse for small screens. Keep cart lines compact, separate them with fine dividers, and reserve the denser panels for totals, forms, and operational workflows. Preserve a clear reading order when columns stack.

## Elevation & Depth

Depth is mostly tonal: linen and light-leather surfaces distinguish supporting regions without enclosing every element in a card. A soft ambient shadow (`0 18px 44px rgb(55 39 31 / 12%)`) is reserved for hero product cards, the open mobile navigation, search suggestions, and authentication cards. Hover states use small movement and color shifts instead of persistent heavy shadows.

### Named Rules
**The Surface-First Rule.** Separate content with background tone, spacing, and hairline borders before adding elevation.

## Shapes

The form language is lightly irregular rather than fully pill-shaped: actions use a 4px / 15px alternating corner silhouette, while fields use a gentler 4px / 11px version. Artwork stages may use larger asymmetric corner cuts or curves. Use circles only for small marks, counters, and abstract artwork details; keep content containers square or softly framed.

## Components

### Buttons
- **Shape:** Asymmetric, gently clipped corners (`4px 15px 4px 15px`).
- **Primary:** Espresso with Warm White text; 48px minimum height and 18px horizontal padding.
- **Hover / Focus:** Darken to Espresso Shade and lift by 2px; retain the visible aged-brass keyboard outline.
- **Secondary / Ghost:** Use Warm White or a transparent surface with a fine leather divider border; hover may fill Espresso as implemented.

### Chips
- **Style:** 3px / 12px asymmetric corners, fine divider border, Espresso Soft text, and transparent or linen background.
- **Selected:** Espresso fill with Warm White text.

### Cards / Containers
- **Corner Style:** Product content remains open; use tonal surfaces and asymmetric treatment only where the component already calls for it.
- **Background:** Parchment for the page, Linen for summaries, Warm White for inputs and product detail tiles.
- **Shadow Strategy:** Follow the limited ambient-shadow rule in Elevation & Depth.
- **Border:** Use Divider Leather for separators and Field Outline for form controls.
- **Internal Padding:** Keep product metadata compact; use more generous spacing in task panels and checkout summaries.

### Inputs / Fields
- **Style:** Warm White fill, Field Outline stroke, 48px minimum height, and asymmetric field corners (`4px 11px 4px 11px`).
- **Focus:** A 3px aged-brass outline with a 3px offset; preserve native keyboard visibility.
- **Error / Disabled:** Use the established danger color for errors and reduced contrast for unavailable options; keep explanatory text visible.

### Navigation
- **Style:** Sticky parchment header with compact, medium-weight Espresso Soft links and an Espresso cart action.
- **Hover / Active:** Links shift to Oxblood; the cart deepens to Espresso Shade and lifts slightly.
- **Mobile:** Replace desktop links with a keyboard-operable disclosure menu below 900px; keep the cart action visible.

### Notice
- **Style:** Notice Line border, Notice Surface background, and Notice Ink text for preview, provider, storage, and guidance states.
- **Success / Error:** Use Olive or Espresso status surfaces for success and Oxblood Pale or Danger text for error states.

### Product Artwork
Use the existing abstract category illustration when the catalog has no photo URL. Keep the illustration saddle-, olive-, or oxblood-tinted and clearly illustrative; never make it look like verified product photography.

## Do's and Don'ts

### Do:
- **Do** use the light leather palette and reserve Espresso for strong actions and brand anchors.
- **Do** preserve the aged-brass `:focus-visible` outline and reduced-motion behavior.
- **Do** keep product cards and cart rows minimal, with category, seller, and price presented as clear factual metadata.
- **Do** use the existing abstract product artwork only as an illustration when no product image is available.

### Don't:
- **Don't** invent product photography, descriptions, reviews, guarantees, or seller claims.
- **Don't** use a large shadow on every card or turn the product grid into a wall of boxed panels.
- **Don't** state a fixed delivery threshold in a currency that differs from the cart's displayed currency.
- **Don't** use oxblood or brass as a second primary-action color.
