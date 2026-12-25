/**
 * Every interface string of the site, in Arabic.
 *
 * The site is Arabic only (`BR-G1`), so there is one dictionary and no locale. The auth strings are
 * the Arabic copy the kept sign-in, sign-up, verification and password screens already used; the
 * layout labels are the prototype's (`design/prototype/*.dc.html`). The sheikh's name, the mosque
 * line and the channel links are not here: they come from `src/config/site.ts` (`BR-G7`).
 *
 * Never put the sheikh's words here (answers, biography, lesson text): those come only from an
 * admin. On a public page, a part whose content is missing is left out (`DESIGN_SYSTEM.md` §9).
 *
 * Each area of the site has a file, and a page downloads the words of the areas that it shows and not those of the whole site
 * (`next.config.mjs` says that these files do nothing but hold words). A new area gets its line in `strings/areas.ts`.
 */
export * as strings from "./strings/areas";
