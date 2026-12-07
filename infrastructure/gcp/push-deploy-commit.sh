#!/usr/bin/env bash
# Commits the pinned image tags and pushes them to main (used by the CI
# promote and release jobs). Retries when main moved in the meantime. A push
# made with the workflow's GITHUB_TOKEN does not start another CI run.
set -euo pipefail
message_file=$1
git config user.name "github-actions[bot]"
git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
git add infrastructure/kubernetes/overlays
if git diff --cached --quiet; then
  echo "Images already pinned; nothing to deploy."
  exit 0
fi
git commit -q -F "$message_file"
for attempt in 1 2 3 4 5; do
  if git push origin HEAD:main; then
    exit 0
  fi
  echo "main moved; rebasing (attempt $attempt)"
  git pull --rebase origin main
done
echo "Could not push the deploy commit" >&2
exit 1
