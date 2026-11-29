import { Button, Popconfirm, Space } from "antd";
import type { AcsAction, AcsActionResult } from "@/domain/entities";
import { useAcsAction } from "@/application/hooks/useAcsDevices";
import { announceError, announceResult } from "./announceResult";

const WOKEN_MESSAGE: Record<AcsAction, string> = {
  summon: "ONT dipanggil; data diperbarui dalam beberapa detik",
  refresh: "Membaca ulang semua parameter",
  reboot: "Perintah reboot dikirim; ONT kembali sekitar 1 menit",
};

export function AcsActions(props: { deviceId: string; canOperate: boolean }) {
  const action = useAcsAction(props.deviceId);
  const run = (a: AcsAction) =>
    action.mutate(a, {
      onSuccess: (res: AcsActionResult) =>
        announceResult(res, WOKEN_MESSAGE[a]),
      onError: announceError,
    });

  return (
    <Space>
      <Button loading={action.isPending} onClick={() => run("summon")}>
        Panggil
      </Button>
      {props.canOperate && (
        <Popconfirm
          title="Reboot ONT ini? Pelanggan akan terputus ±1 menit"
          okText="Ya, reboot"
          cancelText="Batal"
          onConfirm={() => run("reboot")}
        >
          <Button danger loading={action.isPending}>
            Reboot
          </Button>
        </Popconfirm>
      )}
    </Space>
  );
}
