# Owlah Studio Agent Instructions

Multi-tenant SaaS starter forked from Gradex. See [README.md](README.md).

- Work spec-first with SpecKit: `.specify/` and `specs/`. The constitution in
  `.specify/memory/constitution.md` was inherited from Gradex and must be revised for multi-tenancy
  before new features are specified against it.
- Inherited docs under `docs/` describe Gradex; treat Gradex decision records as history, not as
  current authority for this product.
- Never self-approve: every change is reviewed independently against an exact commit range, ending
  with one line `VERDICT: APPROVE` or `VERDICT: REQUEST_CHANGES`.
- Never relax a security, authorization, entitlement or tenant-isolation assertion to get a green run.
- Never commit secrets, `.env` files, credentials, production configuration or real user data.

## Seats

Builder and reviewer seats are assigned per slice and expire when the slice closes. Whoever builds a
slice never reviews it. Inherited Gradex seat decisions (`docs/DECISIONS.md`) are history and confer
no seat in this repository.
