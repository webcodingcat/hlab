// Unit tests of the cloud notice the window's top bar shows next to the
// cloud status. They need no browser.
import { test, expect } from "@playwright/test";
import { cloudNotice } from "../../src/lib/cloudStatus";
import type { CloudState } from "../../src/state";

test.describe("LHOST-02 cloud notice", () => {
  const kvm = { code: "kvm_missing", message: "/dev/kvm is not usable, servers run slower", fatal: false };
  const dns = { code: "dns_conflict", message: "port 53 is taken", fatal: false };
  const running = (problems: CloudState["problems"]): CloudState =>
    ({ state: "running", problems, connection_lost: false, faults: 0 }) as CloudState;

  const cases: { name: string; state: CloudState; warns: boolean }[] = [
    { name: "running with kvm_missing", state: running([kvm]), warns: true },
    { name: "running with kvm_missing among others", state: running([dns, kvm]), warns: true },
    { name: "running without problems", state: running([]), warns: false },
    { name: "running with another problem", state: running([dns]), warns: false },
  ];

  test("LHOST_02", () => {
    for (const tc of cases) {
      const notice = cloudNotice(tc.state);
      if (tc.warns) {
        expect(notice, tc.name).toEqual({ tone: "warning", text: expect.stringContaining("without KVM, servers run slower") });
      } else {
        expect(notice, tc.name).toBeNull();
      }
    }
  });
});
