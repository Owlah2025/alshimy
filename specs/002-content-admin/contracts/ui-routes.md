# Admin routes in 002

All inside the 001 admin layout; the السلاسل والدروس sidebar item is active on every content route,
الإعدادات on settings. Every page renders on the server after the admin gate, and every action is
also checked by the API (001 review note).

| Route | Screen | Prototype |
|---|---|---|
| `/admin/series` | tabs سلاسل · مواد مفردة · علوم · المحذوفات; series table (title, علم, status, state, lessons, last lesson) with filters and إضافة سلسلة | not drawn — AdminImport table pattern |
| `/admin/series/new` | series form | not drawn — AdminContent side-panel fields |
| `/admin/series/[id]` | series editor | **AdminContent** |
| `/admin/series/[id]/bulk-audio` | drop zone, matching table (file, matched lesson, state), confirm, per-row progress | not drawn — AdminImport table pattern |
| `/admin/series?tab=items` | standalone items table with type, علم, state filters | not drawn |
| `/admin/items/new`, `/admin/items/[id]` | standalone editor (lesson fields + type and علم, no number) | AdminContent side panel |
| `/admin/series?tab=taxonomy` | two ordered lists: علوم and item types, with usage counts | not drawn |
| `/admin/series?tab=trash` | deleted series and items, days left, استرجاع | not drawn |
| `/admin/settings` | tabs عام · المديرين · القنوات · الأسئلة (coming soon) | **AdminSettings** |

The visual harness adds `/admin/series`, `/admin/series/<fixture-id>` (lesson 4 selected, as in the
prototype), `/admin/series/<fixture-id>/bulk-audio` (with a fixture match table) and
`/admin/settings` (each tab) at 390 and 1440 px, light and dark. Fixtures reuse the prototype's sample
series «شرح متن أبي شجاع» and its six lessons, in test data only (constitution VI).
