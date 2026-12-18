# alshimy.com

The website of Sheikh Ahmed bin Ali Al-Shimi (مسجد الدفراوي): lesson series and standalone
lectures in video and audio, a live-stream hero, "اسأل الشيخ" with answers by email or Telegram,
optional exams with certificates and ijazahs. Arabic only.

## Where things are

| Path | What it is |
|---|---|
| `docs/product/` | **Source of truth**: vision, PRD, business rules, architecture, design system, operations and costs |
| `design/` | **Visual contract**: the approved prototype (sources, pictures, pattern) — start with `design/README.md` |
| `.specify/memory/constitution.md` | How this project is specified, built and reviewed |
| `specs/` | SpecKit features, one per milestone slice |
| `backend/` | Go API and worker (inherited from Gradex) |
| `frontend/` | Next.js 15 web app (inherited from Gradex) |
| `docs/` (other files), `docs/history/` | Gradex's docs, specs and constitution — history only |

## Starting point

- Source: Gradex, through `Owlah2025/owlah-studio` at `76616d7` (Gradex
  `v3/p2a-entitlement-live-binding` at `16a5c3d1`, 2026-12-11). Fresh history; no shared remote.
- The first commit is that code unchanged. Feature `001` strips what this product does not use and
  renames it; until then the code, module path and branding are still Gradex's.

## Local checks

```bash
cd backend && go build ./... && go test ./...
cd frontend && npm ci && npm test && npx tsc --noEmit -p tsconfig.json
```
