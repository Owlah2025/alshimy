# Analysis: 002 Content Admin

Run on 2026-12-20 with `/speckit-analyze` over spec.md, plan.md and tasks.md against constitution
v1.0.0. Only HIGH and CRITICAL findings were requested. No CRITICAL findings.

| ID | Category | Severity | Location | Finding | Resolution |
|----|----------|----------|----------|---------|------------|
| D1 | Constitution V | HIGH | tasks.md T008, research R2 | The public copy was described as following "sniffing and validation" only; Gradex's media pipeline also runs a malware scan, and skipping it would weaken a kept control | T008 now copies only after the existing scan, sniffing and validation pass; T010 tests that nothing is public before that |
| D2 | Constitution V | HIGH | FR-018, T045 | Demoting a removed admin relied on roles being read per request, with no test that an open session loses admin access at once | T045 now asserts the removed admin's existing session is refused on its next admin request |
| E1 | Coverage | HIGH | SC-002, T019 | Resumable upload was verified only by a manual quickstart step | T019 adds `use-upload.test.ts` proving a dropped part resumes without re-sending finished parts |
| E2 | Coverage | HIGH | FR-015 | No task covered cleanup of uploads that never complete | T010 now tests that the kept multipart cleanup removes abandoned uploads of the new kinds and never attaches them |

## Coverage summary

| Requirement | Tasks |
|---|---|
| FR-001 علوم | T014, T016, T025 |
| FR-002 item types | T039, T041, T044 |
| FR-003 series | T014, T016, T022, T023, T033 |
| FR-004 lessons | T014, T017, T024, T028 |
| FR-005 standalone items | T039, T041, T043 |
| FR-006 publish rule | T004, T014, T017 |
| FR-007 YouTube links | T011, T026, T028, T032 |
| FR-008 hidden reason | T026, T028 |
| FR-009 soft delete, restore, purge | T026, T029, T034 |
| FR-010 edit conflicts | T014, T018, T024 |
| FR-011 audio uploads | T006, T009, T010, T019, T020 |
| FR-012, FR-013 PDF and image limits | T006, T010 |
| FR-014 public after validation | T007, T008, T010 |
| FR-015 abandoned uploads | T010 |
| FR-016 bulk audio | T035–T038 |
| FR-017 settings drive identity | T045, T047, T050 |
| FR-018 admins list | T045, T047, T048, T051 |
| FR-019 audit | T014, T045 |
| FR-020 permission sweep | T013 |
| FR-021 AdminContent | T023, T024, T032 |
| FR-022 AdminSettings | T051 |
| FR-023 undrawn screens | T021, T022, T034, T037, T043, T057 |
| FR-024 Gradex comments, Lighthouse | T052, T053 |
| FR-025 styleguide overflow | T054 |

Metrics after fixes: 25 functional requirements, 61 tasks, 100% coverage, 0 critical issues.
