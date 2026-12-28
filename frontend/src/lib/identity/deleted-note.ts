/**
 * «حسابك اتمسح.» goes from the window to the home page in the memory of this tab: in an address or a storage it would be said
 * again at every reload, and to whoever gets the address.
 */
let waiting = false;

export function noteDeleted(): void {
  waiting = true;
}

/** True once. */
export function takeDeletedNote(): boolean {
  const was = waiting;
  waiting = false;
  return was;
}
