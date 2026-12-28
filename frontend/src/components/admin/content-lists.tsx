"use client";

import dynamic from "next/dynamic";

/** The lists of the other tabs of السلاسل والدروس: a tab downloads its own list, and not those of the three others. */
export const ItemsTable = dynamic(() => import("./items-table").then((file) => file.ItemsTable));
export const TaxonomyLists = dynamic(() => import("./taxonomy-lists").then((file) => file.TaxonomyLists));
export const TrashList = dynamic(() => import("./trash-list").then((file) => file.TrashList));
/** The browser asks for the question of the daily check after the page is there. */
export const UnfoundVideos = dynamic(() => import("./unfound-videos").then((file) => file.UnfoundVideos), { ssr: false });
