# Production infrastructure

Docker Compose is a development stack. Production runs on Kubernetes with
**managed** stateful services. This document is the contract between the
manifests in `infrastructure/kubernetes/` and the platform they run on.

The concrete Google Cloud setup (GKE, Cloud SQL, Argo CD, CI promote and
release jobs) is in [DEPLOY_GCP.md](DEPLOY_GCP.md), including where it takes
deliberate shortcuts against this document.

## 1. Required managed services

| Dependency | Requirement | Why |
|---|---|---|
| PostgreSQL 17 | One logical database **and one role** per service (19). HA (multi-AZ standby), TLS (`sslmode=verify-full`), point-in-time recovery enabled. | Each service owns its data; a shared role would let one compromised service read every database. |
| Kafka 3.x/4.x | ≥ 3 brokers across zones, `default.replication.factor=3`, `min.insync.replicas=2`, TLS + SASL, ACLs per service (produce own topic, consume subscribed topics + own consumer groups). | `acks=all` writes survive a broker loss; ACLs stop one service publishing another's events. |
| Redis | Managed, TLS + AUTH, persistence not required (rate-limit counters only). | Gateway fails closed if Redis is down — size for availability. |
| Object storage | Versioned bucket with object lock for logical backups. | Ransomware / operator-error recovery independent of the database provider. |

## 2. Secrets

Create these before applying the overlay (External Secrets Operator or the
cloud secret manager CSI driver; never commit them):

| Secret | Keys | Mounted by |
|---|---|---|
| `shopclass-databases` | `<SERVICE>_DATABASE_URL` for each service (e.g. `ORDERS_DATABASE_URL`, `ORDER_PROCESSING_DATABASE_URL`) | that service only |
| `shopclass-app` | `METRICS_TOKEN`, `AUTH_GATEWAY_SECRET`, `PAYMENT_WEBHOOK_SECRET`, `IDENTITY_PASSWORD_PEPPER`, `GATEWAY_REDIS_URL`, optional `RAIACCEPT_*`, `SMTP_*`, `EMAIL_FROM`, `ADMIN_ALERT_EMAIL`, `SUPPORT_EMAIL` (same address as `web/app/business.json`), OAuth keys | per-key, see `generate.py` |
| `shopclass-gateway-signing` | `PRINCIPAL_SIGNING_KEY` | **gateway only** |
| `shopclass-tls` | TLS certificate for the public host (cert-manager) | ingress |

Generate the principal key pair with `go run ./platform/principal/cmd/keygen`.
Put `PRINCIPAL_VERIFY_KEY` (public) in the `shopclass-config` ConfigMap and the
signing key in `shopclass-gateway-signing`. Rotate by deploying a new pair
(tokens live 60 seconds, so a rolling restart is sufficient).

## 3. Deploy

```sh
python infrastructure/kubernetes/generate.py          # after changing services
kubectl kustomize infrastructure/kubernetes/overlays/production | kubectl apply -f -
kubectl -n shopclass wait --for=condition=complete job/kafka-topics
```

The overlay pins image tags; CI must replace them with the immutable digests it
built. The namespace enforces the `restricted` Pod Security Standard; every pod
runs non-root with a read-only root filesystem and no Linux capabilities.

Network policy is default-deny ingress: the ingress controller reaches `web`,
`web` reaches `gateway`, `gateway` reaches services, and only the listed
service-to-service calls (catalog → sellers/inventory, checkout → pricing) are
allowed. Add egress policies for your database/Kafka/Redis CIDRs if your CNI
supports them.

## 4. Backup and disaster recovery

Targets: **RPO ≤ 5 minutes, RTO ≤ 1 hour** for the order/payment path.

| Layer | Mechanism | Retention |
|---|---|---|
| PostgreSQL | Provider PITR (continuous WAL archiving) | 35 days |
| PostgreSQL | Nightly logical dump of every database to the object-lock bucket (`pg_dump -Fc`) | 90 days |
| Kafka | Not a system of record: every event is reproducible from service outboxes. Keep topic retention ≥ DLQ replay window (orders/payments 90 days). | per `TOPICS.md` |
| Secrets | Secret manager versioning | per provider |

### Restore runbook (single service database)

1. Scale the service to 0: `kubectl -n shopclass scale deploy/<service> --replicas=0`.
2. Restore the database to a new instance at the target timestamp (provider PITR).
3. Point `<SERVICE>_DATABASE_URL` at the restored instance; scale back to 2.
4. Consumers resume from committed offsets; inbox (`processed_events`) makes
   re-delivered events idempotent. Unpublished outbox rows in the restored
   database are relayed automatically.
5. Reconcile cross-service projections (search/pricing vs catalog; payments vs
   orders) and check the DLQ topics.

### Drills

Run a full restore of the `orders` and `payments` databases into a staging
namespace **every quarter** and record the achieved RPO/RTO. An untested backup
is not a backup.

## 5. Local Compose durability

Compose now uses named volumes for every PostgreSQL database and for Kafka
(`docker compose down` keeps data; `docker compose down -v` deletes it).
Existing stacks created before this change used anonymous volumes: on the next
recreation of a database container its data starts empty unless migrated.
