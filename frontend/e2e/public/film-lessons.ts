import { createHash, randomUUID } from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { expect } from "@playwright/test";
import { sendFilm, uploadFile, type AttachedKind, type UploadDeps } from "../../src/lib/upload/upload";
import type { signedInAdmin } from "./admin-api";

type Admin = Awaited<ReturnType<typeof signedInAdmin>>;

/** Uploads the way the admin panel does, without its screens: the same code, with Node's side of the outside world. */
function uploadDeps(admin: Admin): UploadDeps {
  return {
    request: (method, path, options) => admin.send(method, path, options?.body),
    async putPart(url, body) {
      const response = await fetch(url, { method: "PUT", body });
      if (!response.ok) throw new Error(`the storage answered ${response.status}`);
    },
    sleep: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
    after(ms, run) {
      const timer = setTimeout(run, ms);
      return () => clearTimeout(timer);
    },
    digest: async (file) => createHash("sha256").update(Buffer.from(await file.arrayBuffer())).digest("hex"),
    memory: { getItem: () => null, setItem: () => undefined, removeItem: () => undefined },
    newID: randomUUID,
  };
}

const read = (file: string) => new File([fs.readFileSync(file)], path.basename(file));

/** Stores a file that a form attaches, and answers with its id. */
export async function storeFile(admin: Admin, kind: AttachedKind, file: string): Promise<string> {
  const { assetID } = await uploadFile(uploadDeps(admin), kind, read(file), () => undefined, new AbortController().signal);
  return assetID;
}

/**
 * Puts a film into a lesson, and waits until the run's own worker has prepared it. A film without a sound is accepted,
 * or with `asked` left to wait for an admin's yes.
 */
export async function putFilm(admin: Admin, itemID: string, file: string, { asked = false } = {}): Promise<void> {
  const target = { itemID, onOpened: () => undefined };
  const assetID = await sendFilm(uploadDeps(admin), read(file), target, () => undefined, new AbortController().signal);
  type Item = { own_video: { asset_id: string } | null; video_upload: { status: string } | null };
  const film = async () => {
    const item = (await admin.send("GET", `/items/${itemID}`)) as Item;
    return item.own_video?.asset_id === assetID ? "ready" : item.video_upload?.status;
  };
  await expect.poll(film, { timeout: 180_000 }).toMatch(/^(ready|no_sound|failed)$/);
  if (asked) return expect(await film()).toBe("no_sound");
  if ((await film()) === "no_sound") await admin.send("POST", `/items/${itemID}/video-upload/${assetID}/acceptance`);
  expect(await film(), `the film ${path.basename(file)}`).toBe("ready");
}

/** A series that is published, with lessons without media. `remove` puts it into the trash, so no other spec counts it. */
export async function newSeries(admin: Admin, title: string, lessons: string[]) {
  const categories = (await admin.send("GET", "/categories")) as { data: { id: string }[] };
  const series = (await admin.send("POST", "/series", { title, category_id: categories.data[0].id })) as { id: string; slug: string };
  const items: string[] = [];
  for (const [index, lesson] of lessons.entries()) {
    const { id } = (await admin.send("POST", `/series/${series.id}/lessons`, { number: index + 1, title: lesson, recorded_at: "2026-12-14" })) as { id: string };
    items.push(id);
  }
  return {
    id: series.id,
    slug: series.slug,
    items,
    async publish() {
      for (const id of items) await admin.change("POST", `/items/${id}`, "/state", { state: "published" });
      await admin.change("POST", `/series/${series.id}`, "/state", { state: "published" });
    },
    remove: () => admin.change("DELETE", `/series/${series.id}`),
  };
}
