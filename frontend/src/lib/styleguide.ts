/**
 * Whether `/styleguide` is served (`contracts/ui-routes.md`): a development page that is 404 in
 * production. `APP_ENV=production` always hides it and `APP_ENV=development` always shows it;
 * otherwise a production build (`next start`) hides it and the development server shows it.
 */
export function styleguideEnabled(env: { APP_ENV?: string; NODE_ENV?: string }): boolean {
  if (env.APP_ENV === "production") return false;
  if (env.APP_ENV === "development") return true;
  return env.NODE_ENV !== "production";
}
