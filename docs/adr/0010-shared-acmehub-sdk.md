# Share certificate issuance through acmehub-sdk

The CLI, Caddy plugin, and Kubernetes operator consume the same ACME Hub issue operation through one independent Go module. `acmehub-sdk` owns the JSON exchange, bounded transport and errors, Certificate Material validation, and cache metadata; each Consumer retains its own configuration, credential storage, caching, renewal, retry, and deployment behavior. This concentrates protocol invariants without creating a shared lifecycle policy that would be shallow and misleading.

## Consequences

- The SDK remains standard-library-only and targets Go 1.24. Consumers pin its releases independently; release `integrations/acmehub-sdk/v*` before releasing a Consumer that requires the new version.
- `integrations/go.work` is a permanent local development workspace. CI and release jobs use `GOWORK=off` so they verify the declared module graph rather than silently building a local SDK HEAD.
- Endpoints require HTTPS and redirects are forbidden. Consumers must configure the final issue origin directly instead of relying on upgrade, canonicalization, or trailing-slash redirects.
- `ACME_HUB_ALLOW_INSECURE_LOOPBACK_HTTP=true` is an explicit development/test exception for `localhost` and loopback IP literals only. It never skips TLS verification, never enables redirects, and cannot be combined with `ACME_HUB_PROXY`.
- CLI hooks, sockets, dispatch, and daemon scheduling; Caddy SNI/profile resolution and TTL cache; Kubernetes credentials, endpoint allowlists, reconciliation, and Managed TLS Secret ownership remain in their respective Consumers. ADR-0001 and ADR-0002 are unchanged.
