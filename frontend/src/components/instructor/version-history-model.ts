import type { RestorePreview } from "@/lib/api/authoring";

type HistoryLabels = {
  historyPreviewCounts: string;
  historyPreviewKept: string;
  historyPreviewMoved: string;
  historyPreviewReplaces: string;
  historyUntouched: string;
};

const fill = (template: string, values: Record<string, number>) =>
  Object.entries(values).reduce((text, [key, value]) => text.split(`{${key}}`).join(String(value)), template);

/**
 * The sentences a restore preview is read as, in order. Every number is the server's; a line that
 * would say zero is left out, and the guarantee about what restore never touches always closes it.
 */
export function restorePreviewLines(preview: RestorePreview, labels: HistoryLabels): string[] {
  const lines = [fill(labels.historyPreviewCounts, { sections: preview.sections, lessons: preview.lessons })];
  if (preview.kept_lessons > 0) lines.push(fill(labels.historyPreviewKept, { count: preview.kept_lessons }));
  if (preview.moved_lessons > 0) lines.push(fill(labels.historyPreviewMoved, { count: preview.moved_lessons }));
  if (preview.replaces_draft_changes) lines.push(labels.historyPreviewReplaces);
  lines.push(labels.historyUntouched);
  return lines;
}
