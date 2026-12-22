/**
 * One sound at a time over all the tabs of the site (spec 003, FR-018): the tab in which a sound starts
 * says so, and the others pause. A browser without `BroadcastChannel` has only one sound in each tab.
 */
type Channel = Pick<BroadcastChannel, "postMessage" | "close" | "onmessage">;

const NAME = "alshimy.player";
const TAKEN = "taken";

export type TabsChannel = {
  /** This tab has the sound now. */
  take: () => void;
  close: () => void;
};

export function openTabsChannel(
  onTaken: () => void,
  open: (name: string) => Channel = (name) => new BroadcastChannel(name),
): TabsChannel {
  try {
    const channel = open(NAME);
    channel.onmessage = ({ data }) => data === TAKEN && onTaken();
    return { take: () => channel.postMessage(TAKEN), close: () => channel.close() };
  } catch {
    return { take() {}, close() {} };
  }
}
