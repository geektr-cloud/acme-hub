# acmehub-syncer

Kubernetes operator that syncs TLS certificates from [acme-hub](https://acme.geektr.cloud) into Kubernetes TLS Secrets.

## Overview

acmehub-syncer is a Kubernetes operator (built with kubebuilder + controller-runtime) that acts as a consumer of acme-hub's public PKI endpoints. It watches `ACMEHubCertificate` custom resources, calls acme-hub's `/pki/v1/certificates/issue` endpoint to obtain certificates, and writes them as `kubernetes.io/tls` Secrets for use by Ingress controllers or Gateway API.

This is conceptually identical to the [Caddy plugin](../caddy/) — both consume acme-hub's certificate issuance API, but acmehub-syncer targets Kubernetes.

The acme-hub protocol (endpoint policy, proxy, redirect refusal, response validation and cache metadata) lives in the shared [`acmehub-sdk`](../acmehub-sdk/) Go module. The operator only owns Kubernetes reconciliation and the consumer-side `ACME_HUB_ALLOWED_ENDPOINTS` allowlist.

## CRDs

| CRD | Scope | Description |
|-----|-------|-------------|
| `ACMEHubConsumer` | Namespaced | References a consumer credential Secret (`dsn`, or `endpoint` + `token`) in the same namespace |
| `ClusterACMEHubConsumer` | Cluster | References a consumer credential Secret (`dsn`, or `endpoint` + `token`) in `--cluster-resource-namespace` |
| `ACMEHubCertificate` | Namespaced | Declares desired certificate (domains, Secret name, consumer ref) |

## Installation

```bash
helm repo add acmehub-syncer https://geektr-cloud.github.io/acme-hub
helm install acmehub-syncer acmehub-syncer/acmehub-syncer \
  --namespace acmehub-system --create-namespace
```

The chart deploys into the release namespace (`--namespace`, or
`targetNamespace` for the k3s Helm controller). Override
`clusterResourceNamespace` only when the operator and its consumer credential Secrets
should live somewhere else.

> Upgrading from 0.0.x: `clusterResourceNamespace` now defaults to the release
> namespace instead of the fixed `acmehub-system`. Set it explicitly if your
> `targetNamespace` differs and you want to keep the old placement.

The chart does **not** create or manage the namespace. It must already exist;
use `--create-namespace` (Helm CLI) or `createNamespace: true` (k3s HelmChart)
if you want Helm to create it for you.

> Upgrading from 0.1.2: the chart no longer creates the namespace. Ensure the
> target namespace exists before upgrading.

> Upgrading from 0.1.4: `image.tag` now defaults to `v<appVersion>` instead of
> `latest`, so an upgrade cannot silently reuse an old image cached on the node.
> If you explicitly set `image.tag`, behavior is unchanged. If you want mutable
> `latest` behavior, set `image.tag: latest` and `image.pullPolicy: Always`.

The three CRDs are regular chart resources under `templates/crds/` and are also
annotated with `helm.sh/resource-policy: keep`: Helm upgrades their schemas on
`helm upgrade` but does not delete them on uninstall.

> Upgrading from 0.1.0: the previous chart installed CRDs from a `crds/`
> directory, so the existing CRDs have no Helm ownership metadata. On the first
> 0.1.1 install, set `spec.takeOwnership: true` on the HelmChart (or pass
> `--take-ownership` to Helm), or adopt the CRDs manually:
>
> ```bash
> for crd in acmehubcertificates.acme.geektr.cloud \
>            acmehubconsumers.acme.geektr.cloud \
>            clusteracmehubconsumers.acme.geektr.cloud; do
>   kubectl label crd "$crd" app.kubernetes.io/managed-by=Helm --overwrite
>   kubectl annotate crd "$crd" \
>     meta.helm.sh/release-name=acmehub-syncer \
>     meta.helm.sh/release-namespace=acmehub-system --overwrite
> done
> ```
>
> Subsequent upgrades do not need this flag.

For the k3s Helm controller, create the namespace first or let Helm create it:

```yaml
apiVersion: helm.cattle.io/v1
kind: HelmChart
metadata:
  name: acmehub-syncer
  namespace: kube-system
spec:
  chart: acmehub-syncer
  repo: https://geektr-cloud.github.io/acme-hub
  version: "0.2.0"
  targetNamespace: acmehub-system
  createNamespace: true
```

`createNamespace: true` creates the namespace if it is missing; the chart never
renders or owns a Namespace object.

## Proxy

The operator reads `ACME_HUB_PROXY` at startup. It is used **only** by the
acme-hub API client; the Kubernetes API client is unaffected. Supported schemes
are `http`, `https` and `socks5`. An invalid value fails startup.

```yaml
acmeHubProxy: "http://proxy.example:8080"
```

When the value is empty the client keeps its default transport behavior,
including any process-wide `HTTPS_PROXY` / `NO_PROXY`. When set, the dedicated
client always uses this proxy and ignores `NO_PROXY`.

The proxy cannot be combined with `acmeHubAllowInsecureLoopbackHTTP`; the
operator rejects that combination at startup.

Avoid putting long-lived proxy credentials in this value: it is stored in the
Helm release secret and visible via `helm get values`.

## Endpoint policy

Endpoints must use `https://` by default. The client never follows redirects:
any redirect response is an error, including same-origin redirects. The
request always goes to the configured endpoint origin; there is no fallback and
no TLS verification bypass.

For local development and tests only, `ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP=true`
also accepts `http://` for the exact host `localhost` or a loopback IP literal
(`127.0.0.0/8` and `::1`). It never permits plain HTTP to another host and
never disables certificate verification. The value is parsed once at startup:
empty means false and an invalid boolean fails startup.

## Endpoint allowlist

`ACME_HUB_ALLOWED_ENDPOINTS` optionally restricts which acme-hub origins the
operator will call. It is a comma-separated list of exact `scheme://host[:port]`
origins; paths and wildcards are not supported. Empty allows any valid endpoint
under the policy above.

```yaml
acmeHubAllowedEndpoints: "https://acme.geektr.cloud,https://staging-acme.geektr.cloud"
```

Both the consumer status check and certificate issue path validate the endpoint
with the same policy, including the loopback exception. An endpoint outside the
allowlist makes the consumer NotReady and the certificate issue fail without
sending the token anywhere.

## Quick Start

### 1. Create a consumer credential Secret

```bash
kubectl create secret generic my-acme-hub-credentials \
  --from-literal=dsn='acmehub://0198f0e5-7c6d-7f2a-8b3c-4d5e6f708192:YOUR_ACME_HUB_TOKEN@acme.geektr.cloud'
```

Replace the example UUID with the consumer ID and use the consumer's token. The
consumer ID is informational; authentication still uses the Bearer token. DSN
grammar and token percent-encoding are defined by
[`acmehub-sdk`](../acmehub-sdk/README.md#grammar正式语法).

The existing two-key format remains supported:

```bash
kubectl create secret generic my-acme-hub-credentials \
  --from-literal=endpoint=https://acme.geektr.cloud \
  --from-literal=token=YOUR_ACME_HUB_TOKEN
```

The Secret must contain either `dsn`, or both `endpoint` and `token`. Do not
combine `dsn` with either legacy key. Endpoints must use HTTPS unless the
loopback exception is explicitly enabled. Set `ACME_HUB_ALLOWED_ENDPOINTS` on
the operator to restrict which origins are accepted; for DSN credentials this
check applies to the expanded `https://host[:port]` origin.

### 2. Create an ACMEHubConsumer

```yaml
apiVersion: acme.geektr.cloud/v1alpha1
kind: ACMEHubConsumer
metadata:
  name: my-consumer
  namespace: default
spec:
  secretRef:
    name: my-acme-hub-credentials
```

### 3. Create an ACMEHubCertificate

```yaml
apiVersion: acme.geektr.cloud/v1alpha1
kind: ACMEHubCertificate
metadata:
  name: my-cert
  namespace: default
spec:
  consumerRef:
    kind: ACMEHubConsumer
    name: my-consumer
  secretName: my-tls-secret
  domains:
    - example.com
    - "*.example.com"
```

The operator will call acme-hub's issue endpoint and create a `kubernetes.io/tls` Secret named `my-tls-secret`.

The operator marks the Secret with `acme.geektr.cloud/managed: "true"` and a
controller owner reference. It refuses to overwrite an existing Secret that
lacks that annotation; add the annotation explicitly to opt an existing Secret
into management. Deleting the `ACMEHubCertificate` deletes the Secret only when
the operator owns it.

### Using ClusterACMEHubConsumer

For cluster-wide shared consumers:

```yaml
apiVersion: acme.geektr.cloud/v1alpha1
kind: ClusterACMEHubConsumer
metadata:
  name: shared-consumer
spec:
  secretRef:
    # The Secret must contain dsn, or endpoint + token, and must exist in
    # --cluster-resource-namespace (chart default: release namespace).
    name: shared-credentials
```

```yaml
apiVersion: acme.geektr.cloud/v1alpha1
kind: ACMEHubCertificate
metadata:
  name: my-cert
spec:
  consumerRef:
    kind: ClusterACMEHubConsumer
    name: shared-consumer
  secretName: my-tls-secret
  domains:
    - example.com
```

## Renewal

Certificates are automatically renewed when they reach 90% of their lifetime (configurable via `RenewRatio` in `internal/schedule/renew.go`). The controller requeues after the calculated duration, so renewal happens proactively before expiry.

## Configuration

| Flag | Default | Description |
|------|---------|-------------|
| `--cluster-resource-namespace` | `acmehub-system` | Namespace for ClusterACMEHubConsumer credential Secrets |
| `--max-concurrent-reconciles` | `4` | Maximum concurrent `ACMEHubCertificate` reconciles |
| `--issue-timeout` | `180s` | Timeout for one acme-hub issue request |
| `--metrics-bind-address` | `:8080` | Metrics endpoint address |
| `--health-probe-bind-address` | `:8081` | Health probe endpoint address |
| `--leader-elect` | `false` | Enable leader election |

A cold issuance includes DNS-01 TXT propagation and CA validation and can take
longer than 60 seconds. The operator allows up to 180 seconds for one issue
request; cached certificates and renewals return immediately.

### Helm chart values

| Value | Default | Description |
|-------|---------|-------------|
| `clusterResourceNamespace` | `""` | Namespace for the operator and ClusterACMEHubConsumer credential Secrets. Empty means the release namespace. Must already exist. |
| `image.tag` | `v<appVersion>` | Operator image tag. Empty defaults to the chart's `appVersion` with a `v` prefix, so upgrades do not reuse a cached `latest` image. |
| `image.pullPolicy` | `IfNotPresent` | Image pull policy. |
| `maxConcurrentReconciles` | `4` | Maximum concurrent `ACMEHubCertificate` reconciles. |
| `issueTimeout` | `180s` | Timeout for one acme-hub issue request. |
| `acmeHubProxy` | `""` | Proxy for acme-hub API requests only (`http`, `https`, `socks5`). Empty uses the default transport. Cannot be combined with the loopback HTTP exception. |
| `acmeHubAllowedEndpoints` | `""` | Comma-separated HTTPS origins allowed as acme-hub endpoints. Empty allows any valid endpoint. |
| `acmeHubAllowInsecureLoopbackHTTP` | `false` | Development/test only: accept `http://` for exactly `localhost` or a loopback IP literal. Never disables TLS verification; incompatible with `acmeHubProxy`. |

## RBAC

The operator requires:
- **CRDs**: Full CRUD on all three CRDs + status/finalizers subresources
- **Secrets**: `get`, `list`, `watch` (read consumer credential Secrets) + `create`, `update`, `patch`, `delete` (manage owned TLS Secrets)
- **Leader election**: `get`, `list`, `watch`, `create`, `update`, `patch` on `coordination.k8s.io/leases` in the operator namespace

This is cluster-wide Secret access — standard for certificate management operators. See the generated `config/rbac/role.yaml` for exact rules.

## Security Notes

- **Private keys in etcd**: The issued certificate private keys are stored in TLS Secrets (etcd). Enable [EncryptionConfiguration](https://kubernetes.io/docs/tasks/administer-cluster/encrypt-data/) to encrypt etcd at rest.
- **HTTPS by default, no redirects**: The operator to acme-hub communication must use HTTPS and the client refuses every redirect, including same-origin redirects; requests always go to the final configured origin. The only plain-HTTP exception is the exact `localhost` / loopback-IP escape hatch described above, and TLS verification is never skipped. Private keys are transmitted in the response body.
- **Credentials in Secrets**: A DSN, or the legacy endpoint and token, lives in a consumer credential Secret. A principal that can patch that Secret can still change the endpoint, so configure `ACME_HUB_ALLOWED_ENDPOINTS` when multiple users manage consumers. The allowlist is checked after DSN expansion, before any request is sent.
- **RBAC**: Consumer credential Secrets and TLS Secrets are both sensitive. Scope RBAC permissions carefully. Permission to create `ACMEHubConsumer` or `ACMEHubCertificate` is effectively permission to use Secrets in that namespace; restrict those CRD create permissions accordingly.
- **Managed Secrets**: Only Secrets annotated `acme.geektr.cloud/managed: "true"` or already controlled by the `ACMEHubCertificate` are overwritten or deleted.

## Development

```bash
# Build
make build

# Run locally (requires kubeconfig)
make run

# Run unit tests
go test ./internal/acmehub/ ./internal/schedule/ -v

# Run all tests (requires envtest binaries)
make test

# Generate manifests and deepcopy
make manifests generate

# Lint
make fmt vet
```

## Comparison with Caddy Plugin

| | Caddy Plugin | acmehub-syncer |
|---|---|---|
| Runtime | Caddy server | Kubernetes |
| Config | Caddyfile / JSON | CRD YAML |
| Certificate store | In-memory cache | Kubernetes Secrets |
| Renewal | On TLS handshake | Scheduled (90% lifetime) |
| Auth | Endpoint + token in config | Consumer credential Secret reference |
