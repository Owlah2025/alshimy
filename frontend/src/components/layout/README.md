# Opening a section

`navigation.ts` holds every section of the prototype. One whose feature is not built has `opensIn`: it has no link anywhere, and
its address answers "not found". To open a section, in one commit:

1. add its `page.tsx`;
2. take `opensIn` away wherever its address stands in `navigation.ts`;
3. add it to `e2e/public/pages.ts` or to the sections of `e2e/admin-access.spec.ts`, and to `e2e/visual/pages.ts`.

`navigation.test.ts` fails when a link has no page, when a page has no link, and when two lists disagree.

| Feature | Opens | Also |
|---|---|---|
| `004` | `/admin/import`, `/admin/live` | |
| `005` | nothing: it adds to pages that exist | |
| `006` | `/ask` (open), `/qa` (open), `/admin/questions` (open), the tab الأسئلة (open), and `/admin` as the dashboard | the bottom bar has four places again; the note on `/about` and the button in the menu and the header come back with `askSection`. The page of `/admin` replaces its redirect |
| `007` | `/exams`, `/me`, `/admin/exams`, `/admin/grading` | a student lands on `/me` again: `roleRoot` in `lib/identity/return-to.ts`; the button حسابي comes back with `accountSection` |
| `008` | `/admin/ijazah`, `/admin/templates` | |
