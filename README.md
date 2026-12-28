# Enterprise DevSecOps Pipeline

[![CI](https://github.com/huy8114644/enterprise-devsecops-pipeline/actions/workflows/devsecops-pipeline.yml/badge.svg)](https://github.com/huy8114644/enterprise-devsecops-pipeline/actions/workflows/devsecops-pipeline.yml)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/huy8114644/enterprise-devsecops-pipeline/badge)](https://scorecard.dev/viewer/?uri=github.com/huy8114644/enterprise-devsecops-pipeline)

A Go 1.22 HTTP service and reusable DevSecOps Golden Path pipeline enforcing Gitleaks, Semgrep, Trivy FS/Image SARIF uploads to GitHub Code Scanning, Syft SPDX SBOM generation, GHCR publishing, **Keyless Cosign OIDC signing**, and **GitHub SLSA Build & SBOM Attestations**.

## Architecture and delivery

```mermaid
flowchart LR
  PR[Pull request] --> CI[Go unit tests]
  PR --> Scans[Advisory Gitleaks, Semgrep and Trivy]
  CI --> Build[Docker build]
  Scans --> Build
  Build --> Inventory[Image scan and Syft SBOM]
  Inventory --> Review[Review exact commit and evidence]
  Review -. operator publishes .-> Registry[External OCI registry]
  Registry -. explicit staging deploy .-> Pod[Restricted securityContext]
  Client[HTTP client] --> Service[ClusterIP] --> Pod
  Pod --> Handler[Health and sample order JSON]
  Review -. optional external integration .-> GitOps[Argo CD or Flux]
  GitOps -. not configured here .-> Pod
```

On pushes to `main`, CI builds the hardened distroless image, uploads Gitleaks, Semgrep, Trivy FS, and Trivy Image **SARIF 2.1.0** reports to GitHub Code Scanning, pushes to `ghcr.io/huy8114644/enterprise-devsecops-pipeline`, signs the image digest via **Cosign Keyless OIDC**, and attaches **GitHub Build Provenance + SPDX SBOM Attestations**:

```bash
gh attestation verify oci://ghcr.io/huy8114644/enterprise-devsecops-pipeline:latest --owner huy8114644
```

Stage 2 runs `go vet ./...`, `go test -race -cover -v ./...` (`85.1%` coverage), and ARM64 microbenchmarks (`4.98 µs/op` on `/healthz`, `6.24 µs/op` on rate-limited `/api/v1/orders`). The scheduled `daily-cve-sync.yml` workflow uploads Trivy SARIF and a 30-day audit artifact plus Job Summary without polluting git history. GitOps cluster deployment remains an explicit downstream handoff.

## Structure and configuration

| Path | Purpose |
|---|---|
| `services/order-api/` | Go module, handlers, middleware examples, tests, Dockerfile |
| `security/` | Gitleaks config and custom Semgrep rules |
| `k8s/` | Deployment and Service in namespace `production` |
| `.github/workflows/` | CI and scheduled scanner execution |

| Setting | Default | Actual behavior |
|---|---|---|
| `PORT` (runtime env) | `8080` | HTTP listener; manifests/probes assume 8080 |
| `IMAGE` (Make) | `order-api:local` | Build/run image |
| `GO` (Make) | `go` | Go executable |
| `CONTEXT` (Make) | required for plan | Explicit staging kubeconfig context |

There are no log-level, CORS or rate-limit environment settings. Middleware examples exist but `main.go` currently attaches the mux directly. Orders are synthetic; there is no database or authentication. Supply a reviewed TLS/auth gateway before external exposure.

## Local quickstart

Requires Make, Go 1.22+ and Docker. Scans also need Gitleaks v8, Semgrep, Trivy and advisory database access. Missing tools and findings fail the command.

```bash
make help
make lint test
# Go alternative if unavailable locally:
docker run --rm -v "$PWD/services/order-api:/app" -w /app golang:1.22 go test -race ./...
make scan
make build
make run-local
# In another terminal:
curl --fail http://127.0.0.1:8080/healthz
curl --fail http://127.0.0.1:8080/api/v1/orders
```

`make sbom` inventories `IMAGE`. Tests report coverage without a percentage gate. Legacy JSON digests in `security/reports/` have fixed counts and are not scanner evidence; use raw artifacts for the tested SHA.

## Plan, deploy and rollback

`make plan CONTEXT=staging` performs server-side dry-run only. It needs an existing cluster and `production` namespace. The GHCR tag in the example manifest is illustrative: publish your image, replace it with an immutable digest, then review the manifest diff.

```bash
make plan CONTEXT=staging
# Explicit operator action after review:
kubectl --context staging apply -f k8s/
kubectl --context staging -n production rollout status deployment/order-api
```

Verify health/readiness and connectivity. Roll back to previously reviewed image digests/manifests and check rollout again. Registry access, TLS, secrets and cluster controllers are managed separately.

## Review workflow

See [CONTRIBUTING.md](CONTRIBUTING.md). Use Conventional Commits and include the use case, changed behavior, rollout/rollback, tested SHA and CI link. A green badge for another commit is not evidence for a change. License: [MIT](LICENSE).
