// Unit tests of "Paste text" in the console window: the text becomes the
// key events of a US keyboard, and the events go out one by one with a
// pause after each. They need no browser.
import { test, expect } from "@playwright/test";
import { pasteKeys, typeKeys, PASTE_EVENT_DELAY_MS, type KeyEvent } from "../../src/lib/pasteKeys";

const SHIFT = 0xffe1;
const ENTER = 0xff0d;
const TAB = 0xff09;
const CAPS_LOCK = 0xffe5;

/** press is one key going down and up again. */
function press(keysym: number, code: string): KeyEvent[] {
  return [
    { keysym, code, down: true },
    { keysym, code, down: false },
  ];
}

/** shifted is one key pressed while the left Shift is held. */
function shifted(keysym: number, code: string): KeyEvent[] {
  return [{ keysym: SHIFT, code: "ShiftLeft", down: true }, ...press(keysym, code), { keysym: SHIFT, code: "ShiftLeft", down: false }];
}

/** cp is the code point of a one-character string, its keysym. */
function cp(c: string): number {
  return c.codePointAt(0)!;
}

test.describe("UI-19 key events", () => {
  type Case = { name: string; text: string; capsLock?: boolean | null; events: KeyEvent[]; skipped?: string[] };
  const cases: Case[] = [];

  // Lower and upper case: every letter at its US position, upper case
  // with Shift around it.
  for (const c of "abcdefghijklmnopqrstuvwxyz") {
    const code = "Key" + c.toUpperCase();
    cases.push({ name: `lower case ${c}`, text: c, events: press(cp(c), code) });
    const u = c.toUpperCase();
    cases.push({ name: `upper case ${u}`, text: u, events: shifted(cp(u), code) });
  }

  // Digits.
  for (const d of "0123456789") {
    cases.push({ name: `digit ${d}`, text: d, events: press(cp(d), "Digit" + d) });
  }

  // Every punctuation character of a US keyboard, without and with Shift.
  const unshifted: [string, string][] = [
    [" ", "Space"],
    ["`", "Backquote"],
    ["-", "Minus"],
    ["=", "Equal"],
    ["[", "BracketLeft"],
    ["]", "BracketRight"],
    ["\\", "Backslash"],
    [";", "Semicolon"],
    ["'", "Quote"],
    [",", "Comma"],
    [".", "Period"],
    ["/", "Slash"],
  ];
  for (const [c, code] of unshifted) {
    cases.push({ name: `punctuation ${JSON.stringify(c)}`, text: c, events: press(cp(c), code) });
  }
  const withShift: [string, string][] = [
    ["~", "Backquote"],
    ["!", "Digit1"],
    ["@", "Digit2"],
    ["#", "Digit3"],
    ["$", "Digit4"],
    ["%", "Digit5"],
    ["^", "Digit6"],
    ["&", "Digit7"],
    ["*", "Digit8"],
    ["(", "Digit9"],
    [")", "Digit0"],
    ["_", "Minus"],
    ["+", "Equal"],
    ["{", "BracketLeft"],
    ["}", "BracketRight"],
    ["|", "Backslash"],
    [":", "Semicolon"],
    ['"', "Quote"],
    ["<", "Comma"],
    [">", "Period"],
    ["?", "Slash"],
  ];
  for (const [c, code] of withShift) {
    cases.push({ name: `punctuation with Shift ${JSON.stringify(c)}`, text: c, events: shifted(cp(c), code) });
  }

  // Line ends and tabs.
  cases.push({ name: "newline is Enter", text: "a\nb", events: [...press(cp("a"), "KeyA"), ...press(ENTER, "Enter"), ...press(cp("b"), "KeyB")] });
  cases.push({ name: "CR LF is one Enter", text: "a\r\nb", events: [...press(cp("a"), "KeyA"), ...press(ENTER, "Enter"), ...press(cp("b"), "KeyB")] });
  cases.push({ name: "tab is Tab", text: "a\tb", events: [...press(cp("a"), "KeyA"), ...press(TAB, "Tab"), ...press(cp("b"), "KeyB")] });

  // CapsLock on in the server: pressed before and after the text; off or
  // unknown: not pressed.
  cases.push({
    name: "CapsLock on",
    text: "aA1",
    capsLock: true,
    events: [...press(CAPS_LOCK, "CapsLock"), ...press(cp("a"), "KeyA"), ...shifted(cp("A"), "KeyA"), ...press(cp("1"), "Digit1"), ...press(CAPS_LOCK, "CapsLock")],
  });
  cases.push({ name: "CapsLock off", text: "aA", capsLock: false, events: [...press(cp("a"), "KeyA"), ...shifted(cp("A"), "KeyA")] });
  cases.push({ name: "CapsLock unknown", text: "aA", capsLock: null, events: [...press(cp("a"), "KeyA"), ...shifted(cp("A"), "KeyA")] });

  // Characters without a key on a US keyboard are left out and listed once.
  cases.push({
    name: "characters without a US key",
    text: "aäb€ä€c",
    events: [...press(cp("a"), "KeyA"), ...press(cp("b"), "KeyB"), ...press(cp("c"), "KeyC")],
    skipped: ["ä", "€"],
  });

  for (const c of cases) {
    test(c.name, () => {
      const plan = pasteKeys(c.text, c.capsLock === undefined ? false : c.capsLock);
      expect(plan.events).toEqual(c.events);
      expect([...plan.skipped].sort()).toEqual([...(c.skipped ?? [])].sort());
    });
  }
});

test("UI-19 pacing", async () => {
  // "Ab": Shift down, A down, A up, Shift up, b down, b up.
  const events = pasteKeys("Ab", false).events;
  expect(events.length).toBe(6);

  await test.step("every event is followed by the delay", async () => {
    const log: string[] = [];
    let now = 0;
    const sent = await typeKeys(
      events,
      (e) => log.push(`send ${e.code} ${e.down ? "down" : "up"} at ${now}`),
      () => true,
      async (ms) => {
        log.push(`sleep ${ms}`);
        now += ms;
      },
    );
    expect(PASTE_EVENT_DELAY_MS).toBe(12);
    expect(sent).toBe(events.length);
    const want: string[] = [];
    events.forEach((e, i) => {
      want.push(`send ${e.code} ${e.down ? "down" : "up"} at ${i * 12}`);
      want.push("sleep 12");
    });
    expect(log).toEqual(want);
  });

  await test.step("the connection ends while Shift is held", async () => {
    const sent: KeyEvent[] = [];
    // The connection ends after Shift and A went down.
    const connected = () => sent.length < 2;
    const n = await typeKeys(events, (e) => sent.push(e), connected, async () => {});
    expect(sent.slice(0, 2)).toEqual(events.slice(0, 2));
    const after = sent.slice(2);
    // Typing stops: nothing goes down any more, and b is never sent.
    expect(after.filter((e) => e.down), "keys pressed after the connection ended").toEqual([]);
    expect(sent.some((e) => e.code === "KeyB"), "b sent after the connection ended").toBe(false);
    // No Shift stays held.
    const shift = sent.filter((e) => e.code === "ShiftLeft");
    expect(shift.at(-1)?.down, "the last Shift event releases it").toBe(false);
    expect(n).toBe(sent.length);
  });
});
