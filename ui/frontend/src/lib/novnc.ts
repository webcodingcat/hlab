import type RFB from "@novnc/novnc";

const LOAD_DEADLINE_MS = 5000;
const RETRY_MS = 50;

// Loads noVNC. Its module has a top-level await; under WebKitGTK the dynamic
// import can resolve before it has finished, leaving a default export that is
// not yet a constructor (E202). Import again until it is, within a deadline.
export async function loadRFB(): Promise<typeof RFB> {
  const end = Date.now() + LOAD_DEADLINE_MS;
  for (;;) {
    const m = await import("@novnc/novnc");
    if (typeof m.default === "function") return m.default;
    if (Date.now() >= end) throw new Error("noVNC did not finish loading");
    await new Promise((r) => setTimeout(r, RETRY_MS));
  }
}
