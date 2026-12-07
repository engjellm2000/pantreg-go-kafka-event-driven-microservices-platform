# Deploying Pantreg to Google Cloud

How Pantreg runs on Google Cloud, how to set it up once, and how releases
reach staging and production. The files involved:

| Path | What it is |
|---|---|
| `infrastructure/gcp/setup.sh` | Creates everything in Google Cloud (run once, re-runnable) |
| `infrastructure/kubernetes/components/gke/` | What GKE adds to the base manifests: Google load balancer, managed certificate, Redis |
| `infrastructure/kubernetes/overlays/staging/` | Staging: 1 replica each, small requests, 1 Kafka broker |
| `infrastructure/kubernetes/overlays/production/` | Production: 2+ replicas, autoscaling, 3 Kafka brokers |
| `infrastructure/kubernetes/platform/` | The two Kafka clusters and the Secret Manager connection |
| `infrastructure/argocd/` | Argo CD applications: what the cluster deploys from this repository |
| `infrastructure/kubernetes/set-images.py` | Pins an overlay's images to one commit (used by CI) |
| `.github/workflows/ci.yml` | Tests, images, and the `promote` / `release` jobs |

## 1. The picture

```
 Browser ──https──► Google load balancer (static IP, Google-managed certificate)
                         │
          ┌──────────────┴─────────────── GKE cluster "pantreg" (europe-west3-a) ──┐
          │  namespace shopclass-staging          namespace shopclass (production) │
          │  web → gateway → 19 services          web → gateway → 19 services      │
          │  redis                                redis                            │
          │  namespace kafka-staging (1 broker)   namespace kafka-production (3)   │
          │  argocd · external-secrets · strimzi (operators)                       │
          └──────────────┬──────────────────────────────┬──────────────────────────┘
                         │ private IP                    │ Workload Identity
               Cloud SQL Postgres 17               Secret Manager
               (38 databases: 19 per env)          Artifact Registry (images)
                                                    Cloud Storage (photo buckets)
```

- **One cluster, two namespaces.** Google waives the management fee for one
  zonal cluster, so staging and production share it, kept apart by namespaces
  and network policies.
- **One Cloud SQL instance.** Every service still gets its own database and
  login role, and no role can connect to another database. Staging databases
  live on the same instance to save about 50 €/month. Split them out later if
  staging load ever disturbs production.
- **Kafka in the cluster.** It is run by the Strimzi operator. Managed Kafka
  costs from about 300 €/month; at our size that is not worth it.
- **Secrets in Secret Manager.** The External Secrets operator copies them into
  Kubernetes. Nothing secret is in git or in GitHub.
- **No key files anywhere.** GitHub Actions and External Secrets sign in with
  Workload Identity, which uses short-lived tokens.

## 2. Monthly cost (approximate, check the Google Cloud pricing calculator)

| Item | Approx. |
|---|---|
| GKE management fee (one zonal cluster) | 0 € (free tier) |
| 2 × e2-standard-4 nodes (autoscaling up to 4) | 190–220 € |
| Cloud SQL `db-custom-1-3840`, 20 GB SSD, backups | 50–60 € |
| Load balancer (2 forwarding rules) + static IPs | 20–25 € |
| Persistent disks for Kafka (70 GB) | 7 € |
| Artifact Registry, Cloud Storage, Secret Manager | 5–10 € |
| **Total** | **≈ 270–330 € / month** |

New Google Cloud accounts get $300 credit for 90 days. To cut cost further,
turn on Spot nodes for staging, or scale staging to zero outside working hours.

## 3. One-time setup

### Prerequisites (on your machine)

1. **Google Cloud CLI** from cloud.google.com/sdk. Then run:
   `gcloud auth login` and
   `gcloud components install kubectl gke-gcloud-auth-plugin`.
2. **Go and openssl.** Go is already installed; openssl comes with Git Bash.
3. **A Google Cloud project with billing enabled.** Create it in the console
   and note its **project id**.
4. **A domain.** You need to be able to edit its DNS records.

### Run it

Use Git Bash from the repository root:

```bash
PROJECT_ID=your-project-id DOMAIN=your-domain.com bash infrastructure/gcp/setup.sh infra
```

This takes about 20 minutes, mostly waiting for the cluster and Cloud SQL. It:

1. Enables the APIs and creates Artifact Registry `pantreg`.
2. Creates the private network link to Cloud SQL.
3. Creates the GKE cluster. It uses its own node service account, Dataplane V2
   (so network policies are enforced) and Workload Identity.
4. Creates Cloud SQL Postgres 17:
   - private IP only and encrypted connections only;
   - daily backups kept 14 days;
   - point-in-time recovery over 7 days.
5. Reserves the static IPs `pantreg-staging-ip` and `pantreg-production-ip`.
6. For each environment:
   - a private photo bucket, plus S3-compatible keys only for that bucket;
   - random secrets;
   - an Ed25519 principal key pair;
   - 19 databases with their own roles.
   
   Everything goes into Secret Manager.
7. Lets External Secrets read Secret Manager, and lets GitHub Actions (only this
   repository) push images.
8. Writes your project id, domain and public keys into the overlays.

It then prints four follow-ups:

1. **DNS:** create the two A records it prints:
   - `your-domain.com` points to the production IP;
   - `staging.your-domain.com` points to the staging IP.
2. **GitHub variables** (Settings → Secrets and variables → Actions → *Variables*):
   - `GCP_PROJECT_ID`
   - `GCP_REGION`
   - `GCP_WORKLOAD_IDENTITY_PROVIDER`
   - `GCP_CI_SERVICE_ACCOUNT`
   
   These are not secrets.
3. **GitHub environment** (Settings → Environments → New environment):
   - Name it `production`.
   - Under *Required reviewers*, add yourself.
4. **Commit and push** the edited manifests, then install Argo CD:

```bash
git add infrastructure && git commit -m "Configure the Google Cloud deployment" && git push
PROJECT_ID=your-project-id bash infrastructure/gcp/setup.sh argocd
```

Argo CD then syncs, in order:
1. the operators (Strimzi, External Secrets);
2. Kafka and the secret store;
3. staging and production.

Until the first CI run pins real images, the app pods show `ImagePullBackOff`.
That is expected.

**If the repository is private,** Argo CD needs read access. Add a deploy key
in GitHub (read-only), then register it:
`argocd repo add git@github.com:… --ssh-private-key-path …`, or add it in the
Argo CD UI under Settings → Repositories. In that case also change `repoURL` in
`infrastructure/argocd/` to the `git@github.com:` form.

The Google-managed certificates become *Active* up to an hour after DNS points
at the IPs. Check with `kubectl -n shopclass get managedcertificate`.

## 4. Everyday flow (CI/CD)

```
git push (main)
   └─► CI: Go tests · integration · storefront · Kubernetes render · e2e
          └─► images: build 21 images · Trivy scan · push to Artifact Registry (tag = commit sha)
                 └─► promote: pin overlays/staging to that sha, commit "Deploy abc1234 to staging"
                        └─► Argo CD sees the commit ─► rolling update of staging

git tag v1.0.0 && git push origin v1.0.0
   └─► same CI on the tagged commit
          └─► release: waits for your approval (GitHub "production" environment)
                 └─► pins overlays/production, commit "Release v1.0.0 to production"
                        └─► Argo CD ─► rolling update of production
```

- **Staging always runs the last green commit of `main`.** A red build deploys
  nothing.
- **Production only changes through a tag plus your approval.** Only commits
  that are on `main` can be released.
- **Rolling updates have no downtime.** Deployments use `maxUnavailable: 0`, and
  pods take traffic only once `/readyz` passes.
- **Kafka topics are applied on every sync.** The `kafka-topics` job is an Argo
  CD sync hook.

### Rollback

Revert the deploy commit and push:

```bash
git log --oneline -- infrastructure/kubernetes/overlays/production   # find "Release v1.0.1 to production"
git revert <that commit> && git push
```

Argo CD rolls back to the previous images within a few minutes. Database
migrations are not reverted, so keep migrations backwards-compatible (add
columns, never drop them in the same release).

### Watching

```bash
kubectl -n argocd get applications                 # Synced / Healthy?
kubectl -n shopclass get pods
kubectl -n shopclass logs deploy/orders --tail=100
kubectl -n argocd port-forward svc/argocd-server 8443:443   # UI on https://localhost:8443, user admin
```

## 5. Secrets

Every Secret Manager entry named `<env>-<group>-<KEY>` becomes key `<KEY>` of a
Kubernetes Secret. The groups are:

| Group | Kubernetes Secret |
|---|---|
| `app` | `shopclass-app` |
| `db` | `shopclass-databases` |
| `signing` | `shopclass-gateway-signing` |

**Add an optional key.** Example: Google sign-in in production.

```bash
printf '%s' 'the-client-id'     | gcloud secrets create production-app-GOOGLE_OAUTH_CLIENT_ID --data-file=- --replication-policy=user-managed --locations=europe-west3
printf '%s' 'the-client-secret' | gcloud secrets create production-app-GOOGLE_OAUTH_CLIENT_SECRET --data-file=- --replication-policy=user-managed --locations=europe-west3
kubectl -n shopclass rollout restart deploy/identity     # after at most 1 h refresh, or force: kubectl -n shopclass annotate externalsecret shopclass-app force-sync=$(date +%s) --overwrite
```

The optional keys are:
- `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASSWORD`, `EMAIL_FROM`, `ADMIN_ALERT_EMAIL`
- `GOOGLE_OAUTH_CLIENT_ID`, `GOOGLE_OAUTH_CLIENT_SECRET`
- `RAIACCEPT_USERNAME`, `RAIACCEPT_PASSWORD`, `RAIACCEPT_RETURN_URL`, `RAIACCEPT_NOTIFICATION_URL`

**Rotate a secret.** Add a new version with
`gcloud secrets versions add <name> --data-file=-`, then restart the
deployments that use it.

## 6. Before the first real customer

- [ ] **Legal invoice details.** Set `INVOICE_PLATFORM_LEGAL_NAME`,
  `INVOICE_PLATFORM_TAX_NUMBER` and `INVOICE_PLATFORM_ADDRESS`. They are still
  `REPLACE_WITH_…` in the base ConfigMap. Add them to the production overlay's
  ConfigMap patch.
- [ ] **Google sign-in redirect URI.** In Google Cloud Console → Credentials, add
  `https://<domain>/auth/google/callback` (and the staging one). Use a fresh
  client secret, not the one from development.
- [ ] **Email.** Add the SMTP keys for an email provider. Without them, no
  verification or order emails are sent.
- [ ] **Payments.** Add the live RaiAccept keys and register the notification URL.
- [ ] **Smoke test on staging.** Register, sign in, order with cash on delivery,
  and check that the confirmation email arrives.
- [ ] **Monitoring.** Turn on Google Cloud Managed Service for Prometheus
  (`gcloud container clusters update pantreg --zone europe-west3-a --enable-managed-prometheus`)
  and create uptime checks for both domains.

## 7. Where this is simpler than `PRODUCTION_INFRASTRUCTURE.md`

That document describes the target for larger scale. This setup takes these
shortcuts on purpose:

| Target | Here | Upgrade when |
|---|---|---|
| Kafka over TLS + SASL with per-service ACLs | Plain listener inside the cluster, reachable only from inside it | More teams or services from outside join |
| Highly available Postgres (standby in another zone) | Single-zone Cloud SQL with backups and point-in-time recovery | Revenue justifies roughly double the database cost (`--availability-type=REGIONAL`) |
| `sslmode=verify-full` | `sslmode=require` (encrypted, server certificate not verified) | You mount the Cloud SQL CA certificate into the pods |
| Separate database server for staging | Shared instance, separate databases and roles | Staging load tests affect production |
| Managed Redis | One Redis pod (rate-limit counters only; losing them only resets limits) | The gateway needs Redis to survive node loss |
| Multi-zone cluster | One zone | You need to survive a zone outage |

## 8. Troubleshooting

| Symptom | Look at |
|---|---|
| Pods `CreateContainerConfigError` | `kubectl -n shopclass get externalsecret`: a Secret Manager entry is missing or not readable |
| Pod exits with "refusing to start: … hold published development values" | A secret still holds a `development-only` value; set a real one |
| Certificate stays `Provisioning` | DNS A record not pointing at the static IP yet (`dig +short <domain>`) |
| Load balancer returns 502 | `kubectl -n shopclass describe ingress shopclass`, then check that the web pods are Ready |
| Kafka pods missing | `kubectl -n kafka-production get kafka,kafkanodepool` and the Strimzi operator logs in namespace `strimzi` |
| promote job fails to push | Branch protection on `main` must allow `github-actions[bot]` to push, or switch the job to open a pull request |
