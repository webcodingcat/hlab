import type { CloudState } from "../state";

// cloudNotice is the warning the top bar shows next to the cloud status, or
// null: a running cloud whose servers run without KVM.
export function cloudNotice(c: CloudState): { tone: "warning"; text: string } | null {
  if (c.state === "running" && c.problems.some((p) => p.code === "kvm_missing")) {
    return { tone: "warning", text: "Running without KVM, servers run slower" };
  }
  return null;
}
