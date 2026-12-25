import { execFileSync } from "child_process";
import fs from "fs";
import { e2eDatabaseEnvironment, RUN_STATE_FILE_PATH, SEED_BINARY_PATH } from "../src/lib/api/e2e-infrastructure";

/** What an admin, the worker and the bot do to a question; `questionStates` of `backend/cmd/e2e-seed`. */
export type QuestionState = "drafted" | "linked" | "answered" | "corrected" | "closed" | "deleted";

/** Brings a question into the next state, as the asker's page finds it then. */
export function moveQuestion(code: string, state: QuestionState): void {
  const { dbName } = JSON.parse(fs.readFileSync(RUN_STATE_FILE_PATH, "utf-8"));
  execFileSync(SEED_BINARY_PATH, ["-move-question", code, "-to", state], { env: { ...process.env, ...e2eDatabaseEnvironment(dbName) }, stdio: "pipe" });
}
