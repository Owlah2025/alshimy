"use client";

import { NotFoundContent } from "./not-found-content";
import { PublicFrame } from "./public-frame";

/** The page for an address that no page has: the "not found" content in the frame of the site. */
export function UnknownAddress({ footer }: { footer: React.ReactNode }) {
  return (
    <PublicFrame footer={footer}>
      <NotFoundContent />
    </PublicFrame>
  );
}
