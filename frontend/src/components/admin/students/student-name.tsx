"use client";

import * as React from "react";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { fieldCode } from "@/lib/admin/messages";
import { studentsApi, type StudentAccount } from "@/lib/api/admin-students";
import { cleanName, nameMistake, type NameMistake } from "@/lib/identity/full-name";
import { strings } from "@/lib/strings";
import { Notice } from "../notice";
import { describe } from "../panel";
import { useAction } from "../use-action";

const words = strings.students;

/** An admin corrects the name of a student, also a locked one (BR-A3). The rules are those of the sign-up (BR-A2). */
export function StudentName({ student, onSaved, onCancel }: { student: StudentAccount; onSaved: (student: StudentAccount) => void; onCancel: () => void }) {
  const id = React.useId();
  const [name, setName] = React.useState(student.name);
  const [mistake, setMistake] = React.useState<NameMistake | null>(null);
  const field = React.useRef<HTMLInputElement>(null);
  const { run, busy, error } = useAction();
  React.useEffect(() => field.current?.focus(), []);

  const refused = mistake ?? (fieldCode(error, "name") as NameMistake | undefined);
  const said = refused ? words.mistakes[refused] : undefined;
  return (
    <form
      noValidate
      className="flex flex-col gap-3"
      onSubmit={(event) => {
        event.preventDefault();
        const found = nameMistake(name);
        setMistake(found);
        if (found) return field.current?.focus();
        void run(async () => onSaved(await studentsApi.rename(student.id, student.version, cleanName(name))));
      }}
    >
      <Field compact announceError label={words.name} htmlFor={id} error={said}>
        <Input
          {...describe(id, said)}
          ref={field}
          autoComplete="off"
          controlSize="sm"
          className="font-display text-[19px]"
          value={name}
          onChange={(event) => setName(event.target.value)}
        />
      </Field>
      <Notice value={error && !said ? { error } : null} />
      <div className="flex gap-2">
        <Button type="submit" size="sm" className="text-small" disabled={busy}>
          {words.save}
        </Button>
        <Button type="button" variant="secondary" size="sm" className="text-small" disabled={busy} onClick={onCancel}>
          {strings.content.cancel}
        </Button>
      </div>
    </form>
  );
}
