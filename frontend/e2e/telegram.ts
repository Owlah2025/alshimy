import { expect } from "@playwright/test";
import { telegramOrigin } from "../src/lib/api/e2e-ports";

/** The token the run's worker shows to its Telegram in memory. A spec looks for it where no token may be. */
export const BOT_TOKEN = "100000000:e2e-bot-token-canary-of-no-bot";

/** The bot's name there (`backend/internal/telegram/telegramtest`). */
export const BOT_NAME = "alshimy_example_bot";

export type TelegramMessage = {
  kind: "text" | "voice";
  text: string;
  duration_sec?: number;
  button?: string;
  button_url?: string;
  from_webhook?: boolean;
};

/** Gives the Telegram in memory an order (`specs/006-ask-the-sheikh/contracts/delivery.md`, "Telegram in memory"). */
export async function telegram(order: { do: string } & Record<string, unknown>): Promise<TelegramMessage[]> {
  const answer = await fetch(`${telegramOrigin()}/do`, { method: "POST", body: JSON.stringify(order) });
  const said = await answer.text();
  expect(answer.ok, `${order.do}: ${said}`).toBe(true);
  return said ? (JSON.parse(said) as TelegramMessage[]) : [];
}
