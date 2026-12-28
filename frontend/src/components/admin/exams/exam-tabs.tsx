import { attemptsHref } from "@/lib/exams/attempt-list";
import { strings } from "@/lib/strings";
import { AdminTabs } from "../admin-tabs";

const words = strings.attemptList;

/** The two parts of an exam in the panel: what it asks, and who took it (D23). */
export function ExamTabs({ series, attempts, active }: { series: string; attempts: number; active: keyof typeof words.tabs }) {
  return (
    <AdminTabs
      dense
      label={words.tabsAria}
      tabs={[
        { href: `/admin/exams/${series}`, label: words.tabs.build, active: active === "build" },
        { href: attemptsHref(series), label: words.tabs.attempts, active: active === "attempts", count: attempts },
      ]}
    />
  );
}
