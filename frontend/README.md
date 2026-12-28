# alshimy.com frontend

The Next.js web app of alshimy.com, the website of Sheikh Ahmed bin Ali Al-Shimi. It is Arabic
only, right to left, with light and dark themes.

What the site does is decided by [`../docs/product/`](../docs/product/); how it looks is decided by
the approved prototype in [`../design/`](../design/README.md) and the tokens in
[`../docs/product/DESIGN_SYSTEM.md`](../docs/product/DESIGN_SYSTEM.md).

## Stack

- Next.js 15 App Router and React 18, TypeScript with `strict: true`
- Tailwind CSS with the `sh.*` ramp and the semantic HSL tokens, Radix primitives
- `next-themes` and Lucide icons (stroke 1.75)
- Amiri (headings) and IBM Plex Sans Arabic (everything else), served by `next/font`

## Commands

From `frontend/`:

```bash
npm ci
npm run dev
npm run lint
npm run typecheck
npm test          # unit tests (Node test runner)
npm run build
npm run test:e2e  # Playwright; needs the local stack (Postgres, Redis, Mailpit, MinIO) and Go
```

## Configuration

- `ALSHIMY_API_ORIGIN`: where `/api/*` is proxied in development and the API the container talks to.
- `SITE_*` (`SITE_NAME`, `SITE_SHEIKH_NAME`, `SITE_SHEIKH_SHORT_NAME`, `SITE_MOSQUE_LINE`,
  `SITE_URL`, `SITE_YOUTUBE_URL`, `SITE_FACEBOOK_URL`, `SITE_TELEGRAM_URL`,
  `SITE_TELEGRAM_BOT_URL`): the first values of the site identity, read only through `src/config/site.ts`
  and inlined at build time. They stand in while the API does not answer. The values in use come from
  `/admin/settings` through `src/lib/site-settings.ts`; `SITE_URL` is changed on the server only.

## Structure

```text
src/
├── app/          # routes: (auth)/auth/..., the Arabic-only root layout, metadata, global CSS
├── components/   # ui (restyled primitives), auth, common, layout, media (HLS player), brand
├── config/       # site.ts, the single source of the site identity
└── lib/          # strings/ (all interface copy, a file for each area), API client, identity, formatters
```

Use the design tokens and the existing components; raw hex colours are not allowed under
`src/components` (a unit test enforces it).
