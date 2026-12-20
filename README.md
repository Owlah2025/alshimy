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
| `docs/LOCAL_DEVELOPMENT.md` | Run the site locally, create the first admin, run the checks |
| `docs/history/` | Gradex's docs, specs and constitution — history only |

## Starting point

- Source: Gradex, through `Owlah2025/owlah-studio` at `76616d7` (Gradex commit `16a5c3d1`,
  2026-12-11). Fresh history; no shared remote.
- The first commit is that code unchanged. Feature `001` stripped what this product does not use and
  renamed the rest to alshimy.

## Local development

See [docs/LOCAL_DEVELOPMENT.md](docs/LOCAL_DEVELOPMENT.md): start the stack with
`cd backend && docker compose up -d --build`, create the first admin, and run the checks.
