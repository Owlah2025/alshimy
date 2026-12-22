"use client";

import * as React from "react";
import { siteConfig, type SiteConfig } from "@/config/site";

const SiteContext = React.createContext<SiteConfig>(siteConfig);

/** Hands the settings the root layout read to the parts that render in the browser. */
export function SiteProvider({ site, children }: { site: SiteConfig; children: React.ReactNode }) {
  return <SiteContext.Provider value={site}>{children}</SiteContext.Provider>;
}

/** The site's identity in a client component; a server component awaits `getSite()`. */
export function useSite(): SiteConfig {
  return React.useContext(SiteContext);
}
