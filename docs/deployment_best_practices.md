# Deployment Best Practices

## Packaging
- Use multi-stage Docker build (builder + distroless runtime).
- Compile static binary with `CGO_ENABLED=0` and `-trimpath`.
- Inject build metadata (`VERSION`, `COMMIT_SHA`, `BUILD_TIME`) using `ldflags`.
- Run as non-root user in runtime image.

## Layer Optimization
- Copy `go.mod` and `go.sum` first, then run `go mod download`.
- Copy source files after dependency layer is cached.
- Use strict `.dockerignore` to reduce build context.

## Private Network and Sandboxing
- Deploy service privately (internal ingress where possible).
- Restrict egress to required endpoints only (DB, AI service, object storage).
- Use minimal runtime image (`distroless`), read-only filesystem, and no privileged mode.
- Keep service account permissions least-privilege.

## Secrets Management
- Never copy `.env` into container image.
- Inject runtime secrets via secret manager and environment binding.
- Rotate secrets periodically.

## Release Management and Versioning
- Keep base version in `VERSION` file (SemVer format).
- CI generates:
  - immutable image tag: commit SHA
  - human-readable version tag: `VERSION-dev.<short-sha>` (or release tag when using `CI_COMMIT_TAG`)
- Promote the same image artifact across environments (dev, staging, prod) without rebuilding.

## Recommended Rollout
- Deploy canary or blue/green where available.
- Gate rollout with health checks and SLO metrics.
- Roll back automatically if error rate or latency thresholds are exceeded.
