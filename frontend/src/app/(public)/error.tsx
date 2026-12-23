"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { ErrorState } from "@/components/common/error-state";
import { SitePage } from "@/components/public/page-main";
import { strings } from "@/lib/strings";

/** A public page whose content did not arrive, with the site around it (D4). Its status is 500. */
export default function PublicError({ reset }: { error: Error; reset: () => void }) {
  const router = useRouter();
  const { title, body, retry } = strings.public.error;
  return (
    <SitePage>
      <ErrorState
        className="mx-auto max-w-xl"
        title={title}
        detail={body}
        retryLabel={retry}
        onRetry={() =>
          React.startTransition(() => {
            router.refresh();
            reset();
          })
        }
        testID="public-error"
      />
    </SitePage>
  );
}
