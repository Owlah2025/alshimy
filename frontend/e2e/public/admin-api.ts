import { request } from "@playwright/test";
import { frontendOrigin } from "../../src/lib/api/e2e-ports";
import { ADMIN } from "../session/principals";
import { issueSession } from "../session/sign-in";

type Method = "GET" | "POST" | "PATCH" | "PUT" | "DELETE";

/**
 * The admin panel's own requests, without its screens: what an admin changes while a visitor looks.
 * Each change is sent with the version the record has now, as the panel does.
 */
export async function signedInAdmin() {
  const session = issueSession(ADMIN);
  const api = await request.newContext({
    baseURL: frontendOrigin(),
    extraHTTPHeaders: {
      Cookie: `${session.cookie_name}=${session.cookie_value}`,
      Origin: frontendOrigin(),
      "X-CSRF-Token": session.csrf_token,
    },
  });
  const send = async (method: Method, path: string, data?: unknown, version?: number) => {
    const response = await api.fetch(`/api/v1/admin${path}`, {
      method,
      data,
      headers: version === undefined ? {} : { "If-Match": String(version) },
    });
    if (!response.ok()) throw new Error(`${method} ${path}: ${response.status()} ${await response.text()}`);
    return response.status() === 204 ? null : response.json();
  };
  /** Changes some of the settings, and returns what they were. */
  const setSettings = async (changes: Record<string, unknown>): Promise<Record<string, unknown>> => {
    const { version, updated_at, youtube_channel, youtube_channel_problem, telegram_bot, ...settings } = await send("GET", "/site-settings");
    await send("PUT", "/site-settings", { ...settings, ...changes }, version);
    return Object.fromEntries(Object.keys(changes).map((name) => [name, settings[name]]));
  };
  return {
    setSettings,
    /** Changes a series (`/series/…`) or a lesson (`/items/…`) that is not deleted. */
    async change(method: Method, record: string, action = "", data?: unknown): Promise<void> {
      const { version } = await send("GET", record);
      await send(method, `${record}${action}`, data, version);
    },
    /** Brings back a deleted record from the trash. */
    async restore(record: string): Promise<void> {
      const { data } = await send("GET", "/trash");
      const deleted = (data as { id: string; version: number }[]).find(({ id }) => record.endsWith(id));
      if (!deleted) throw new Error(`${record} is not in the trash.`);
      await send("POST", `${record}/restore`, undefined, deleted.version);
    },
    /** Puts a link into «قناة يوتيوب» of the settings, and returns the one that was there. */
    async setYouTube(link: string | null): Promise<string | null> {
      return (await setSettings({ youtube_url: link })).youtube_url as string | null;
    },
    send,
    close: () => api.dispose(),
  };
}
