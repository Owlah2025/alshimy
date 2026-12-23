import assert from "node:assert/strict";
import { test } from "node:test";
import { openTabsChannel } from "./tabs-channel";

/** The tabs of one browser: a message reaches every channel but the one that sent it. */
function browser() {
  const channels = new Set<{ onmessage: ((event: MessageEvent) => unknown) | null }>();
  return (name: string) => {
    assert.equal(name, "alshimy.player");
    const channel = {
      onmessage: null as ((event: MessageEvent) => unknown) | null,
      postMessage(data: unknown) {
        for (const other of channels) if (other !== channel) other.onmessage?.({ data } as MessageEvent);
      },
      close: () => void channels.delete(channel),
    };
    channels.add(channel);
    return channel;
  };
}

test("a sound that starts in one tab pauses the others, and not itself", () => {
  const open = browser();
  const paused: string[] = [];
  const first = openTabsChannel(() => paused.push("first"), open);
  openTabsChannel(() => paused.push("second"), open);
  const third = openTabsChannel(() => paused.push("third"), open);
  first.take();
  assert.deepEqual(paused, ["second", "third"]);
  third.close();
  first.take();
  assert.deepEqual(paused, ["second", "third", "second"]);
});

test("another message pauses nothing", () => {
  const open = browser();
  let paused = false;
  openTabsChannel(() => (paused = true), open);
  open("alshimy.player").postMessage("hello");
  assert.equal(paused, false);
});

test("a browser that has no channels plays all the same", () => {
  const tabs = openTabsChannel(
    () => assert.fail("nobody can take the sound"),
    () => {
      throw new ReferenceError("BroadcastChannel is not defined");
    },
  );
  assert.doesNotThrow(() => tabs.take());
  assert.doesNotThrow(() => tabs.close());
});
