#!/usr/bin/env bash
# Creates Pantreg's Google Cloud environment: one GKE cluster with staging and
# production, one Cloud SQL Postgres instance, Artifact Registry, photo buckets,
# Secret Manager entries, static IPs, and keyless GitHub Actions sign-in.
# Re-runnable: what exists is kept, and secrets are never regenerated.
#
# Usage (Git Bash or Cloud Shell, signed in with `gcloud auth login`):
#   PROJECT_ID=my-project DOMAIN=pantreg.com bash infrastructure/gcp/setup.sh infra
#   git add -A infrastructure && git commit -m "Configure GCP" && git push
#   PROJECT_ID=my-project bash infrastructure/gcp/setup.sh argocd
# Step by step with explanations: docs/DEPLOY_GCP.md
set -euo pipefail

: "${PROJECT_ID:?set PROJECT_ID to your Google Cloud project id}"
REGION=${REGION:-europe-west3}           # Frankfurt
ZONE=${ZONE:-${REGION}-a}
GITHUB_REPO=${GITHUB_REPO:-engjellm2000/pantreg-go-kafka-event-driven-microservices-platform}
ARGOCD_VERSION=${ARGOCD_VERSION:-v3.5.5}
CLUSTER=pantreg
SQL_INSTANCE=pantreg-db
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
SERVICES_WITH_DB="analytics cart catalog checkout commissions fraud fulfilment identity inventory invoicing
  notifications order-processing orders payments pricing reviews search sellers settlements"

gcloud config set project "$PROJECT_ID" >/dev/null
PROJECT_NUMBER=$(gcloud projects describe "$PROJECT_ID" --format='value(projectNumber)')
step() { printf '\n== %s\n' "$*"; }
exists() { "$@" >/dev/null 2>&1; }
random() { openssl rand -hex 32; }

# Secret Manager entries are created once; a re-run keeps the existing value.
put_secret_once() {
  if exists gcloud secrets describe "$1"; then
    echo "  keep    $1"
  else
    printf '%s' "$2" | gcloud secrets create "$1" --replication-policy=user-managed \
      --locations="$REGION" --data-file=- >/dev/null
    echo "  created $1"
  fi
}
read_secret() { gcloud secrets versions access latest --secret="$1"; }

infra() {
  : "${DOMAIN:?set DOMAIN, e.g. pantreg.com (staging becomes staging.<DOMAIN>)}"

  step "APIs"
  gcloud services enable container.googleapis.com sqladmin.googleapis.com artifactregistry.googleapis.com \
    secretmanager.googleapis.com iamcredentials.googleapis.com sts.googleapis.com compute.googleapis.com \
    servicenetworking.googleapis.com storage.googleapis.com

  step "Artifact Registry (images built by CI)"
  exists gcloud artifacts repositories describe pantreg --location="$REGION" ||
    gcloud artifacts repositories create pantreg --repository-format=docker --location="$REGION" \
      --description="Pantreg service images"

  step "Private network path from GKE to Cloud SQL"
  exists gcloud compute addresses describe google-managed-services-default --global ||
    gcloud compute addresses create google-managed-services-default --global --purpose=VPC_PEERING \
      --prefix-length=16 --network=default
  gcloud services vpc-peerings connect --service=servicenetworking.googleapis.com \
    --ranges=google-managed-services-default --network=default 2>/dev/null ||
    gcloud services vpc-peerings update --service=servicenetworking.googleapis.com \
      --ranges=google-managed-services-default --network=default --force

  step "Node service account (least privilege)"
  NODE_SA=pantreg-nodes@$PROJECT_ID.iam.gserviceaccount.com
  exists gcloud iam service-accounts describe "$NODE_SA" ||
    gcloud iam service-accounts create pantreg-nodes --display-name="Pantreg GKE nodes"
  for role in roles/logging.logWriter roles/monitoring.metricWriter roles/monitoring.viewer \
      roles/stackdriver.resourceMetadata.writer roles/artifactregistry.reader; do
    gcloud projects add-iam-policy-binding "$PROJECT_ID" --member="serviceAccount:$NODE_SA" \
      --role="$role" --condition=None >/dev/null
  done

  step "GKE cluster (zonal: the free tier covers its management fee)"
  exists gcloud container clusters describe "$CLUSTER" --zone="$ZONE" ||
    gcloud container clusters create "$CLUSTER" --zone="$ZONE" --release-channel=regular \
      --machine-type=e2-standard-4 --num-nodes=2 --enable-autoscaling --min-nodes=2 --max-nodes=4 \
      --disk-type=pd-balanced --disk-size=50 --service-account="$NODE_SA" \
      --enable-dataplane-v2 --enable-ip-alias --network=default \
      --workload-pool="$PROJECT_ID.svc.id.goog" --enable-shielded-nodes \
      --addons=HttpLoadBalancing,GcePersistentDiskCsiDriver
  gcloud container clusters get-credentials "$CLUSTER" --zone="$ZONE"

  step "Cloud SQL Postgres 17 (private IP only, daily backups, point-in-time recovery)"
  exists gcloud sql instances describe "$SQL_INSTANCE" || {
    gcloud sql instances create "$SQL_INSTANCE" --database-version=POSTGRES_17 --edition=ENTERPRISE \
      --tier=db-custom-1-3840 --region="$REGION" \
      --network="projects/$PROJECT_ID/global/networks/default" --no-assign-ip \
      --storage-type=SSD --storage-size=20 --storage-auto-increase \
      --backup-start-time=02:00 --enable-point-in-time-recovery --retained-transaction-log-days=7 \
      --retained-backups-count=14 --ssl-mode=ENCRYPTED_ONLY --database-flags=max_connections=300
  }
  put_secret_once admin-postgres-password "$(random)"
  gcloud sql users set-password postgres --instance="$SQL_INSTANCE" \
    --password="$(read_secret admin-postgres-password)" >/dev/null
  SQL_IP=$(gcloud sql instances describe "$SQL_INSTANCE" --format='value(ipAddresses[0].ipAddress)')

  step "Static IPs for the load balancers"
  for env in staging production; do
    exists gcloud compute addresses describe "pantreg-$env-ip" --global ||
      gcloud compute addresses create "pantreg-$env-ip" --global
  done

  for env in staging production; do
    step "$env: photo bucket, secrets, databases"
    bucket="$PROJECT_ID-$env-media"
    exists gcloud storage buckets describe "gs://$bucket" ||
      gcloud storage buckets create "gs://$bucket" --location="$REGION" \
        --uniform-bucket-level-access --public-access-prevention
    media_sa="pantreg-media-$env@$PROJECT_ID.iam.gserviceaccount.com"
    exists gcloud iam service-accounts describe "$media_sa" ||
      gcloud iam service-accounts create "pantreg-media-$env" --display-name="Pantreg $env photos"
    gcloud storage buckets add-iam-policy-binding "gs://$bucket" --member="serviceAccount:$media_sa" \
      --role=roles/storage.objectAdmin >/dev/null
    # S3-compatible access keys (HMAC) for the catalog and reviews services.
    if ! exists gcloud secrets describe "$env-app-S3_ACCESS_KEY"; then
      read -r access_id hmac_secret < <(gcloud storage hmac create "$media_sa" --format='value(metadata.accessId,secret)')
      put_secret_once "$env-app-S3_ACCESS_KEY" "$access_id"
      put_secret_once "$env-app-S3_SECRET_KEY" "$hmac_secret"
    fi
    put_secret_once "$env-app-S3_ENDPOINT" "https://storage.googleapis.com"

    redis_password=$(random)
    put_secret_once "$env-app-REDIS_PASSWORD" "$redis_password"
    put_secret_once "$env-app-GATEWAY_REDIS_URL" "redis://:$(read_secret "$env-app-REDIS_PASSWORD")@redis:6379/0"
    for key in METRICS_TOKEN AUTH_GATEWAY_SECRET PAYMENT_WEBHOOK_SECRET IDENTITY_PASSWORD_PEPPER; do
      put_secret_once "$env-app-$key" "$(random)"
    done

    # Ed25519 pair: the gateway signs with the private half; services verify
    # with the public half, which goes into the overlay's ConfigMap.
    if ! exists gcloud secrets describe "$env-signing-PRINCIPAL_SIGNING_KEY"; then
      pair=$(cd "$ROOT" && go run ./platform/principal/cmd/keygen)
      put_secret_once "$env-signing-PRINCIPAL_SIGNING_KEY" "$(sed -n 's/^PRINCIPAL_SIGNING_KEY=//p' <<<"$pair")"
      put_secret_once "$env-public-PRINCIPAL_VERIFY_KEY" "$(sed -n 's/^PRINCIPAL_VERIFY_KEY=//p' <<<"$pair")"
    fi

    # One database and one login role per service; no role can connect to
    # another service's database.
    sql=""
    for service in $SERVICES_WITH_DB; do
      key="$(tr 'a-z-' 'A-Z_' <<<"$service")_DATABASE_URL"
      exists gcloud secrets describe "$env-db-$key" && { echo "  keep    $env-db-$key"; continue; }
      name="${env}_$(tr '-' '_' <<<"$service")"
      password=$(random)
      sql+="
DO \$\$ BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '$name') THEN CREATE ROLE $name LOGIN PASSWORD '$password';
  ELSE ALTER ROLE $name PASSWORD '$password'; END IF;
END \$\$;
GRANT $name TO postgres;
SELECT 'CREATE DATABASE $name OWNER $name' WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = '$name')\\gexec
REVOKE ALL ON DATABASE $name FROM PUBLIC;
"
      pending_secrets+=("$env-db-$key=postgres://$name:$password@$SQL_IP:5432/$name?sslmode=require")
    done
    if [ -n "$sql" ]; then
      echo "  creating databases in $SQL_INSTANCE (one-off psql pod in the cluster)"
      kubectl run "pantreg-psql-$env" --rm -i --restart=Never --quiet --image=postgres:17-alpine \
        --env="PGPASSWORD=$(read_secret admin-postgres-password)" -- \
        psql -v ON_ERROR_STOP=1 -q -h "$SQL_IP" -U postgres -d postgres <<<"$sql"
      for entry in "${pending_secrets[@]}"; do put_secret_once "${entry%%=*}" "${entry#*=}"; done
    fi
    pending_secrets=()
  done

  step "External Secrets may read Secret Manager (Workload Identity, no key file)"
  gcloud projects add-iam-policy-binding "$PROJECT_ID" --role=roles/secretmanager.secretAccessor --condition=None \
    --member="principal://iam.googleapis.com/projects/$PROJECT_NUMBER/locations/global/workloadIdentityPools/$PROJECT_ID.svc.id.goog/subject/ns/external-secrets/sa/external-secrets" >/dev/null

  step "GitHub Actions may push images (Workload Identity Federation, no key file)"
  exists gcloud iam workload-identity-pools describe github --location=global ||
    gcloud iam workload-identity-pools create github --location=global --display-name="GitHub Actions"
  exists gcloud iam workload-identity-pools providers describe github --workload-identity-pool=github --location=global ||
    gcloud iam workload-identity-pools providers create-oidc github --workload-identity-pool=github --location=global \
      --issuer-uri=https://token.actions.githubusercontent.com \
      --attribute-mapping=google.subject=assertion.sub,attribute.repository=assertion.repository \
      --attribute-condition="assertion.repository == '$GITHUB_REPO'"
  CI_SA=pantreg-ci@$PROJECT_ID.iam.gserviceaccount.com
  exists gcloud iam service-accounts describe "$CI_SA" ||
    gcloud iam service-accounts create pantreg-ci --display-name="Pantreg CI (GitHub Actions)"
  gcloud artifacts repositories add-iam-policy-binding pantreg --location="$REGION" \
    --member="serviceAccount:$CI_SA" --role=roles/artifactregistry.writer >/dev/null
  gcloud iam service-accounts add-iam-policy-binding "$CI_SA" --role=roles/iam.workloadIdentityUser \
    --member="principalSet://iam.googleapis.com/projects/$PROJECT_NUMBER/locations/global/workloadIdentityPools/github/attribute.repository/$GITHUB_REPO" >/dev/null

  step "Writing project, domain and public keys into the manifests"
  cd "$ROOT/infrastructure"
  for file in kubernetes/overlays/*/kustomization.yaml kubernetes/overlays/*/managed-certificate.yaml \
      kubernetes/platform/cluster-secret-store.yaml; do
    sed -i -e "s/PANTREG_GCP_PROJECT/$PROJECT_ID/g" -e "s/pantreg\.example/$DOMAIN/g" \
      -e "s/europe-west3-docker\.pkg\.dev/$REGION-docker.pkg.dev/g" "$file"
  done
  for env in staging production; do
    verify_key=$(read_secret "$env-public-PRINCIPAL_VERIFY_KEY")
    sed -i "s|REPLACE_WITH_$(tr a-z A-Z <<<"$env")_PRINCIPAL_VERIFY_KEY|$verify_key|" "kubernetes/overlays/$env/kustomization.yaml"
  done

  cat <<EOF

Done. Next:
 1. DNS: point these A records at the static IPs
      $DOMAIN          -> $(gcloud compute addresses describe pantreg-production-ip --global --format='value(address)')
      staging.$DOMAIN  -> $(gcloud compute addresses describe pantreg-staging-ip --global --format='value(address)')
 2. GitHub > Settings > Secrets and variables > Actions > Variables:
      GCP_PROJECT_ID                  $PROJECT_ID
      GCP_REGION                      $REGION
      GCP_WORKLOAD_IDENTITY_PROVIDER  projects/$PROJECT_NUMBER/locations/global/workloadIdentityPools/github/providers/github
      GCP_CI_SERVICE_ACCOUNT          $CI_SA
 3. GitHub > Settings > Environments: create "production" with yourself as required reviewer.
 4. Commit and push the edited manifests, then run: PROJECT_ID=$PROJECT_ID bash infrastructure/gcp/setup.sh argocd
EOF
}

argocd() {
  gcloud container clusters get-credentials "$CLUSTER" --zone="$ZONE"
  if grep -rq "PANTREG_GCP_PROJECT\|REPLACE_WITH_" "$ROOT/infrastructure/kubernetes/overlays" "$ROOT/infrastructure/kubernetes/platform"; then
    echo "Placeholders are still in the manifests: run the infra step first and push its changes." >&2
    exit 1
  fi
  step "Argo CD $ARGOCD_VERSION"
  kubectl create namespace argocd --dry-run=client -o yaml | kubectl apply -f -
  kubectl apply -n argocd --server-side --force-conflicts \
    -f "https://raw.githubusercontent.com/argoproj/argo-cd/$ARGOCD_VERSION/manifests/install.yaml"
  kubectl -n argocd rollout status deploy/argocd-repo-server --timeout=300s
  kubectl apply -f "$ROOT/infrastructure/argocd/root.yaml"
  cat <<EOF

Argo CD now syncs: operators -> Kafka and secret store -> staging and production.
Watch it:   kubectl -n argocd get applications
Web UI:     kubectl -n argocd port-forward svc/argocd-server 8443:443   (https://localhost:8443)
Password:   kubectl -n argocd get secret argocd-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d
EOF
}

pending_secrets=()
case "${1:-}" in
  infra) infra ;;
  argocd) argocd ;;
  *) echo "usage: $0 infra|argocd" >&2; exit 2 ;;
esac
