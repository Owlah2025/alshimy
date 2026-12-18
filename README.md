# Owlah Studio

Starter for a multi-tenant SaaS that lets academies launch their own branded video-course
platforms. It is forked from the Gradex codebase (a single-tenant, bilingual Arabic/English
video-course platform) and starts a fresh history; it shares no remote with Gradex.

## Starting point

- Source: Gradex `v3/p2a-entitlement-live-binding` at `16a5c3d1d385c918833d4e8057c7b7296048c1ef`
  (2026-12-11).
- Stack: Go API (`backend/`, PostgreSQL, Redis, S3-compatible storage), Next.js 15 frontend
  (`frontend/`), Playwright end-to-end suites.
- Spec-driven: SpecKit lives in `.specify/` (constitution in `.specify/memory/constitution.md`) and
  feature specs in `specs/`. Project skills are in `.agents/skills/`.

## Not carried over

Gradex production and operations material (`deploy/`, launch records and evidence, review
artefacts, audits), environment files, database dumps and backups. The code is still single-tenant:
branding, domain and settings are Gradex's and there is no tenant model or payment gateway yet.

## Payments direction

Each academy connects its own payment gateway account; students pay the academy directly. Owlah
Studio provides the integration only and never holds academy funds.

## Local checks

```bash
cd backend && go build ./... && go test ./...
cd frontend && npm ci && npm test && npx tsc --noEmit -p tsconfig.json
```
