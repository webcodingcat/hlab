// Pasted text as the key events of a US keyboard (pure, no Wails runtime).
// The server expects a US layout: a printable ASCII character is its
// keysym (the code point) on the key at its US position, with the left
// Shift around it when the character needs Shift.

export type KeyEvent = { keysym: number; code: string; down: boolean };
/** skipped: the distinct characters without a key on a US keyboard. */
export type PastePlan = { events: KeyEvent[]; skipped: string[] };

/** Pause after each event, so the server's keyboard driver keeps up. */
export const PASTE_EVENT_DELAY_MS = 12;

const KEYSYM_SHIFT_L = 0xffe1;
const KEYSYM_ENTER = 0xff0d;
const KEYSYM_TAB = 0xff09;
const KEYSYM_CAPS_LOCK = 0xffe5;

type Key = { code: string; shift: boolean };

// The US keys: unshifted characters and their shifted partners.
const PAIRS: [string, string, string][] = [
  ["`", "~", "Backquote"],
  ["1", "!", "Digit1"],
  ["2", "@", "Digit2"],
  ["3", "#", "Digit3"],
  ["4", "$", "Digit4"],
  ["5", "%", "Digit5"],
  ["6", "^", "Digit6"],
  ["7", "&", "Digit7"],
  ["8", "*", "Digit8"],
  ["9", "(", "Digit9"],
  ["0", ")", "Digit0"],
  ["-", "_", "Minus"],
  ["=", "+", "Equal"],
  ["[", "{", "BracketLeft"],
  ["]", "}", "BracketRight"],
  ["\\", "|", "Backslash"],
  [";", ":", "Semicolon"],
  ["'", '"', "Quote"],
  [",", "<", "Comma"],
  [".", ">", "Period"],
  ["/", "?", "Slash"],
];

const KEYS = new Map<string, Key>();
KEYS.set(" ", { code: "Space", shift: false });
for (const [plain, shifted, code] of PAIRS) {
  KEYS.set(plain, { code, shift: false });
  KEYS.set(shifted, { code, shift: true });
}
for (const lower of "abcdefghijklmnopqrstuvwxyz") {
  const code = "Key" + lower.toUpperCase();
  KEYS.set(lower, { code, shift: false });
  KEYS.set(lower.toUpperCase(), { code, shift: true });
}

function press(keysym: number, code: string): KeyEvent[] {
  return [
    { keysym, code, down: true },
    { keysym, code, down: false },
  ];
}

/** pasteKeys turns text into US-keyboard key events: Shift (ShiftLeft)
 *  around shifted characters, "\n" and "\r\n" as Enter, "\t" as Tab, and
 *  CapsLock pressed before and after when capsLock is true. */
export function pasteKeys(text: string, capsLock: boolean | null): PastePlan {
  const events: KeyEvent[] = [];
  const skipped: string[] = [];
  if (capsLock === true) events.push(...press(KEYSYM_CAPS_LOCK, "CapsLock"));
  for (const c of text.replace(/\r\n/g, "\n")) {
    if (c === "\n" || c === "\r") {
      events.push(...press(KEYSYM_ENTER, "Enter"));
    } else if (c === "\t") {
      events.push(...press(KEYSYM_TAB, "Tab"));
    } else {
      const key = KEYS.get(c);
      if (!key) {
        if (!skipped.includes(c)) skipped.push(c);
        continue;
      }
      const keysym = c.codePointAt(0)!;
      if (key.shift) events.push({ keysym: KEYSYM_SHIFT_L, code: "ShiftLeft", down: true });
      events.push(...press(keysym, key.code));
      if (key.shift) events.push({ keysym: KEYSYM_SHIFT_L, code: "ShiftLeft", down: false });
    }
  }
  if (capsLock === true) events.push(...press(KEYSYM_CAPS_LOCK, "CapsLock"));
  return { events, skipped };
}

/** typeKeys sends the events one by one with delayMs after each; it stops
 *  when connected() turns false, releasing a held Shift if it still can,
 *  and returns the number of events sent. */
export async function typeKeys(
  events: KeyEvent[],
  send: (e: KeyEvent) => void,
  connected: () => boolean,
  sleep: (ms: number) => Promise<void>,
  delayMs: number = PASTE_EVENT_DELAY_MS,
): Promise<number> {
  let sent = 0;
  let shiftHeld = false;
  for (const e of events) {
    if (!connected()) {
      if (shiftHeld) {
        try {
          send({ keysym: KEYSYM_SHIFT_L, code: "ShiftLeft", down: false });
          sent++;
        } catch {
          // the connection is gone
        }
      }
      return sent;
    }
    send(e);
    sent++;
    if (e.code === "ShiftLeft") shiftHeld = e.down;
    await sleep(delayMs);
  }
  return sent;
}
