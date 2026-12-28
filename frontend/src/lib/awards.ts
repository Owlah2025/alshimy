import type { SeriesCard } from "./api/public-types";

type Award = SeriesCard["award_type"];

/**
 * Certificates and ijazahs (008) come after the launch (Ahmed, 2026-12-28). Until then no page of a visitor or a student names
 * the award of a series. The panel still sets and shows it, and nothing stored changes. `true` brings the words back.
 */
const AWARDS_ARE_OPEN: boolean = false;

/** The award of a series as visitors and students may see it. */
export const shownAward = (award: Award): Award => (AWARDS_ARE_OPEN ? award : "none");
