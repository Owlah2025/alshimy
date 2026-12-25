import { isPrivilegedSurface } from "./restricted-navigation";

/**
 * Goes on after signing in. Into the signed-in pages it is a page load, not a step inside the app: Back
 * would take such a step back without the browser asking, and a film that is being sent would stop.
 * The link to the panel in the menu of the site is a page load for the same reason.
 */
export function enter(destination: string, router: { push: (href: string) => void }, load = (href: string) => window.location.assign(href)): void {
  if (isPrivilegedSurface(destination.split(/[?#]/)[0])) load(destination);
  else router.push(destination);
}
