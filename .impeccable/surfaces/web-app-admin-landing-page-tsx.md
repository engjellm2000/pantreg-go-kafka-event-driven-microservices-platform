---
version: 1
slug: "web-app-admin-landing-page-tsx"
primary_target: "web/app/admin/landing/page.tsx"
related_targets: ["web/app/admin/landing/landing-editor.tsx","web/app/managed-homepage.tsx"]
---

# Landing editor

## Scope and mode
Operate surface for authorized ShopClass administrators and product/marketing editors. The task is to manage the public homepage through predefined sections rather than code.

## Audience and task
Editors can change Albanian headings and copy, curate catalog products or categories, add or remove supported blocks, hide sections, and change their order. The primary actions are save draft, inspect an authenticated storefront preview, and publish.

## Content and constraints
Product names, prices, sellers, discounts, and availability come from the live catalog; section controls cannot invent or override them. Use the existing ShopClass Leather Ledger interface, keep all actions keyboard-operable and responsive, and validate internal links. The editor supports structured templates only, not arbitrary markup or free-form positioning.

## Direction and memorable moment
A calm operational section list makes the homepage's order and visibility legible at a glance. Each section expands into only its relevant controls; the preview opens the actual storefront using the saved draft and clearly marks it unpublished.

## Unresolved
Media uploads, scheduled publishing, revision history, and multi-editor conflict resolution are outside this first version.
