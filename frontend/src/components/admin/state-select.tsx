import { Select } from "@/components/ui/select";
import { canMove } from "@/lib/admin/publish";
import type { PublishState } from "@/lib/api/content";
import { strings } from "@/lib/strings";

const order: PublishState[] = ["published", "draft", "hidden"];

/** «النشر» (AdminContent artboard). A state the record cannot move to from here is not offered. */
export function StateSelect({
  id,
  from,
  value,
  onChange,
}: {
  id: string;
  from: PublishState;
  value: PublishState;
  onChange: (state: PublishState) => void;
}) {
  return (
    <Select id={id} controlSize="sm" value={value} onChange={(event) => onChange(event.target.value as PublishState)}>
      {order.map((state) => (
        <option key={state} value={state} disabled={!canMove(from, state)}>
          {strings.content.states[state]}
        </option>
      ))}
    </Select>
  );
}
