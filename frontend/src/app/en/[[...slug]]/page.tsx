import { notFound } from "next/navigation";

/**
 * The site has no English version (`BR-G1`, FR-005). An address under `/en` — including the
 * old locale prefix that inherited links may still carry — answers "not found" instead of falling through
 * to an Arabic page.
 */
export default function EnglishAddress(): never {
  notFound();
}
