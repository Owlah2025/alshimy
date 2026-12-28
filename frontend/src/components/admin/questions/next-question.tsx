"use client";

import * as React from "react";
import Link from "next/link";
import { Button } from "@/components/ui/button";
import { questionsApi } from "@/lib/api/admin-questions";
import { strings } from "@/lib/strings";

const words = strings.desk;

/** «السؤال اللي بعده», after an answer went out: the one that waits the longest. */
export function NextQuestion() {
  const [next, setNext] = React.useState<string | null | undefined>(undefined);
  React.useEffect(() => {
    void questionsApi.waiting().then(
      ({ data }) => setNext(data.at(0)?.id ?? null),
      () => setNext(null),
    );
  }, []);
  if (next === undefined) return null;
  return next === null ? (
    <p className="flex flex-wrap items-center gap-x-2 text-small text-muted-foreground">
      {words.allDone}
      <Link href="/admin/questions" className="inline-flex min-h-11 items-center font-semibold text-primary hover:underline">
        {words.toList}
      </Link>
    </p>
  ) : (
    <Button asChild variant="secondary" className="w-full">
      <Link href={`/admin/questions/${next}`}>{words.next}</Link>
    </Button>
  );
}
