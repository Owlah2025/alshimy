"use client";

import * as React from "react";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { confirmSession } from "@/lib/api/admin-students";
import { ProblemError } from "@/lib/api/problem";
import { strings } from "@/lib/strings";
import { describe } from "../panel";

const words = strings.students.again;

const codeOf = (error: unknown) => (error instanceof ProblemError ? error.problem.code : null);

/**
 * For what an admin does with a password typed just now (research R16). `run` does the work; when the server wants the
 * password first it answers false, and `field` asks for it inside the same window. The next `run` sends it before the work.
 */
export function usePasswordAgain() {
  const id = React.useId();
  const [asks, setAsks] = React.useState(false);
  const [password, setPassword] = React.useState("");
  const [wrong, setWrong] = React.useState(false);
  const input = React.useRef<HTMLInputElement>(null);
  React.useEffect(() => {
    if (asks) input.current?.focus();
  }, [asks]);

  const reset = React.useCallback(() => {
    setAsks(false);
    setPassword("");
    setWrong(false);
  }, []);

  const run = async (work: () => Promise<void>): Promise<boolean> => {
    if (asks) {
      setWrong(false);
      try {
        await confirmSession(password);
      } catch (error) {
        if (codeOf(error) !== "AUTHENTICATION_FAILED") throw error;
        setWrong(true);
        setPassword("");
        input.current?.focus();
        return false;
      }
    }
    try {
      await work();
    } catch (error) {
      if (codeOf(error) !== "RECENT_AUTHENTICATION_REQUIRED") throw error;
      setAsks(true);
      return false;
    }
    reset();
    return true;
  };

  const error = wrong ? words.wrong : undefined;
  const field = asks ? (
    <Field compact announceError label={words.label} htmlFor={id} hint={words.body} error={error} className="mt-3">
      <Input
        {...describe(id, error, words.body)}
        ref={input}
        type="password"
        dir="ltr"
        controlSize="sm"
        autoComplete="current-password"
        value={password}
        onChange={(event) => setPassword(event.target.value)}
      />
    </Field>
  ) : null;
  return { run, reset, field, missing: asks && password === "" };
}
