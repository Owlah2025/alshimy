"use client";

import dynamic from "next/dynamic";

/**
 * Next.js puts `app/not-found.tsx` into every page of the site, and its scripts would come along: the panel loaded the player
 * and the menus of the public site, 49 kB that it never shows. This way they are asked for when an address is not found. The
 * server still sends the whole page, also without JavaScript.
 */
export const UnknownAddressOnRequest = dynamic(() => import("./unknown-address").then(({ UnknownAddress }) => UnknownAddress));
