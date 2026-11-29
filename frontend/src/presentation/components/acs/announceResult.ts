import { message } from "antd";
import type { AcsActionResult } from "@/domain/entities";

export function announceResult(res: AcsActionResult, woken: string) {
  if (res.woken) {
    message.success(woken);
    return;
  }
  message.info(
    "Tugas diantrekan; berjalan saat ONT inform berikutnya (≤5 menit)",
  );
}

export function announceError(error: unknown) {
  message.error(
    error instanceof Error && error.message
      ? error.message
      : "Aksi gagal dijalankan",
  );
}
