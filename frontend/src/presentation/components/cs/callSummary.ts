import type { CsCallRecord, CsCallStatus } from "@/domain/entities";

/** What a row says under the name, by how the call went. */
const STATUS_LABEL: Record<CsCallStatus, string> = {
  ringing: "Berdering",
  answered: "Sedang bicara",
  completed: "",
  missed: "Tak terjawab",
  rejected: "Ditolak",
  unanswered: "Tidak diangkat",
  failed: "Gagal",
};

export function callerName(call: CsCallRecord): string {
  return call.customerName || `+${call.phone}`;
}

export function callSummary(call: CsCallRecord): string {
  const label = STATUS_LABEL[call.status];
  if (label) return label;
  return call.direction === "in" ? "Masuk" : "Keluar";
}

/** A missed call is the one a CS has to act on, so it is the one in red. */
export function isMissed(call: CsCallRecord): boolean {
  return call.direction === "in" && call.status === "missed";
}

/**
 * The missed calls nobody has dealt with: an incoming call nobody answered,
 * with no later call to or from that number that got through. calls is newest
 * first, as the history comes. Shared by every CS, because it is worked out
 * from the history rather than from what one browser heard ring.
 */
export function openMissedCalls(calls: CsCallRecord[]): CsCallRecord[] {
  const reached = new Set<string>();
  const open: CsCallRecord[] = [];
  for (const call of calls) {
    if (call.status === "completed" || call.status === "answered") {
      reached.add(call.phone);
    } else if (isMissed(call) && !reached.has(call.phone)) {
      open.push(call);
    }
  }
  return open;
}
