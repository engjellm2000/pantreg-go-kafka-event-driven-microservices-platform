#!/usr/bin/env python3
"""Pins every image of an overlay to one registry and tag (used by CI).

    python infrastructure/kubernetes/set-images.py staging \
        europe-west3-docker.pkg.dev/<project>/pantreg <git sha>

Rewrites the `images:` lines of overlays/<overlay>/kustomization.yaml in
place and fails if an image line is missing, so a deploy never half-updates.
"""
import re
import sys
from pathlib import Path

SERVICES = ["web", "gateway", "identity", "catalog", "sellers", "pricing", "search", "inventory", "cart", "checkout",
            "orders", "fraud", "payments", "order-processing", "fulfilment", "invoicing", "notifications", "reviews",
            "commissions", "settlements", "analytics"]


def main(overlay: str, registry: str, tag: str) -> None:
    if not re.fullmatch(r"[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}", tag):
        sys.exit(f"invalid image tag {tag!r}")
    if not re.fullmatch(r"[a-z0-9.-]+(/[a-z0-9._-]+)+", registry):
        sys.exit(f"invalid registry {registry!r}")
    path = Path(__file__).resolve().parent / "overlays" / overlay / "kustomization.yaml"
    text = path.read_text(encoding="utf-8")
    for service in SERVICES:
        pattern = re.compile(r"^  - \{ name: shopclass/" + re.escape(service) + r",.*\}$", re.MULTILINE)
        line = f'  - {{ name: shopclass/{service}, newName: {registry}/{service}, newTag: "{tag}" }}'
        text, count = pattern.subn(line, text)
        if count != 1:
            sys.exit(f"{path}: expected one image line for {service}, found {count}")
    path.write_text(text, encoding="utf-8")


if __name__ == "__main__":
    if len(sys.argv) != 4:
        sys.exit(__doc__)
    main(*sys.argv[1:])
