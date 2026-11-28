import dayjs from "dayjs";
import relativeTime from "dayjs/plugin/relativeTime";
import "dayjs/locale/id";

dayjs.extend(relativeTime);

export function formatDbm(dbm?: number): string {
  return dbm === undefined || dbm === null ? "—" : `${dbm.toFixed(1)} dBm`;
}

export function formatAgo(at?: string): string {
  // Per call, not global: a dependency switches dayjs's global locale.
  return at ? dayjs(at).locale("id").fromNow() : "—";
}

export const NOT_AVAILABLE = "tidak tersedia";

export function formatUptime(seconds?: number): string {
  if (seconds === undefined || seconds === null) return "—";
  const days = Math.floor(seconds / 86_400);
  const hours = Math.floor((seconds % 86_400) / 3_600);
  const minutes = Math.floor((seconds % 3_600) / 60);
  const parts = [
    days && `${days} hari`,
    hours && `${hours} jam`,
    `${minutes} menit`,
  ].filter(Boolean);
  return parts.join(" ");
}

export function formatTime(at?: string): string {
  return at ? dayjs(at).format("DD/MM HH:mm:ss") : "—";
}
