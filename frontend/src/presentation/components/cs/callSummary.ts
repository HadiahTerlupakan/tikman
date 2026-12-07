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
