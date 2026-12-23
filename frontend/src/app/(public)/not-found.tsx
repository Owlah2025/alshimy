import type { Metadata } from "next";
import { NotFoundContent } from "@/components/public/not-found-content";
import { strings } from "@/lib/strings";

export const metadata: Metadata = { title: strings.notFound.title };

/** For a series, a lesson or an item that is missing or not public, inside the public layout. */
export default NotFoundContent;
