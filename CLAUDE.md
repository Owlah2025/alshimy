# alshimy.com Agent Instructions

The website of Sheikh Ahmed bin Ali Al-Shimi, built from the Gradex codebase. See
[README.md](README.md).

## Before you start

1. Read the constitution: [.specify/memory/constitution.md](.specify/memory/constitution.md).
2. Read the product docs in [docs/product/](docs/product/). They are the only authority for what
   this product does. `docs/` outside `docs/product/` and everything in `docs/history/` describes
   Gradex: it explains the inherited code and decides nothing.
3. For any screen, read [design/README.md](design/README.md): the approved prototype is the visual
   contract.

## Rules

- Work spec-first with SpecKit: `.specify/` and `specs/`. One numbered feature per milestone slice
  (`PRD.md` §8).
- Never self-approve: every slice is reviewed in a separate session against an exact commit range,
  and the review ends with one line `VERDICT: APPROVE` or `VERDICT: REQUEST_CHANGES`. Whoever
  builds a slice never reviews it.
- UI changes ship with screenshots at 390×844 and 1440×900, light and dark, next to the matching
  `design/screens/*.png`.
- Never write or generate the sheikh's words (answers, biography, ijazah or lesson text). Use the
  bracketed placeholders from the prototype in design and tests only; on the published site, leave out a section
  whose content is missing.
- Never relax a security, authorization, rate-limit or validation assertion to get a green run.
- Never commit secrets, `.env` files, credentials, production configuration or real user data.
- Arabic only, RTL, design tokens only (no raw hex in components).

## Seats

Builder and reviewer seats are assigned per slice and expire when the slice closes. Inherited
Gradex or Owlah Studio seat decisions confer no seat in this repository.
