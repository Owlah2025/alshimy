# Analysis: 001 Foundation Shell

Run on 2026-12-18 with `/speckit-analyze` over spec.md, plan.md and tasks.md against constitution
v1.0.0. Only HIGH and CRITICAL findings were requested.

| ID | Category | Severity | Location | Finding | Resolution |
|----|----------|----------|----------|---------|------------|
| D1 | Constitution V | CRITICAL | tasks.md T005 | T005 allowed deleting `identity/compromised.go`, which is the compromised-password check, not a device feature. Deleting it would weaken a security control. | T005 now keeps `compromised.go` and `hibp*.go` explicitly |
| D2 | Constitution V | HIGH | spec.md, PRD §8 | No 2FA for admins makes Turnstile on sign-in a required control, but Gradex has none and no spec owned it | Spec 007 owns it; spec 009 must not deploy without it (spec Assumptions, PRD table) |
| E1 | Coverage | HIGH | FR-022 | No task proved that only tests of removed capabilities were deleted | New T070: list every deleted test with its reason for the reviewer |
| E2 | Coverage | HIGH | SC-005, T039 | Accessibility checks covered public and auth pages but not the admin layout | T039 now includes `/admin` signed in as admin |

## Coverage summary

| Requirement | Tasks |
|---|---|
| FR-001 strip | T003–T011, T019–T023 |
| FR-002 keep | T005–T010, T016, T021 |
| FR-003 roles | T005, T012, T048 |
| FR-004 rename | T017, T018, T056 |
| FR-005 Arabic only | T024, T038 |
| FR-006 baseline | T012, T013 |
| FR-007 docs to history | T001, T018 |
| FR-008 local stack | T057–T059 |
| FR-009–FR-013 design foundation | T026–T037 |
| FR-014 public layout | T040–T047 |
| FR-015 admin layout | T052, T053 |
| FR-016 coming soon | T046, T047, T053 |
| FR-017 site configuration | T025 |
| FR-018 style guide | T062, T063 |
| FR-019 screenshots | T064–T066 |
| FR-020 auth pages | T019, T023 |
| FR-021 accessibility | T039, T041, T047 |
| FR-022 kept security tests | T005, T008, T017, T070 |
| FR-023 CI | T061, T066 |

Metrics after fixes: 23 functional requirements, 73 tasks, 100% requirement coverage, 0 open
critical issues.
