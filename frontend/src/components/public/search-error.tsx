import { ErrorState } from "@/components/common/error-state";
import type { Answered } from "@/lib/api/search";
import { strings } from "@/lib/strings";

const words = strings.public.search;

/** Why a search has no answer, with a way to try again. */
export function SearchError({ answer, onRetry }: { answer: Answered<unknown> | null; onRetry: () => void }) {
  if (answer === null || answer.kind === "found") return null;
  return (
    <ErrorState
      className="mt-3.5"
      title={words[answer.kind]}
      detail={answer.kind === "limited" ? words.limitedBody : strings.public.error.body}
      retryLabel={strings.public.error.retry}
      onRetry={onRetry}
      testID="search-error"
    />
  );
}
