import dayjs from "dayjs";
import relativeTime from "dayjs/plugin/relativeTime";

dayjs.extend(relativeTime);

export function formatDbm(dbm?: number): string {
  return dbm === undefined || dbm === null ? "—" : `${dbm.toFixed(1)} dBm`;
}

export function formatAgo(at?: string): string {
  return at ? dayjs(at).fromNow() : "—";
}
