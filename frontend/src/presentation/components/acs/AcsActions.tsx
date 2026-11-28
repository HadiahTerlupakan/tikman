import { Button, Popconfirm, Space, message } from "antd";
import type { AcsAction, AcsActionResult } from "@/domain/entities";
import { useAcsAction } from "@/application/hooks/useAcsDevices";

export function AcsActions(props: { deviceId: string; canOperate: boolean }) {
  const action = useAcsAction(props.deviceId);
  const run = (a: AcsAction) =>
    action.mutate(a, {
      onSuccess: (res: AcsActionResult) =>
        res.woken
          ? message.success("ONT dipanggil")
          : message.info(
              "Tugas diantrekan; berjalan saat ONT inform berikutnya (≤5 menit)",
            ),
      onError: () => message.error("Aksi gagal dijalankan"),
    });

  return (
    <Space>
      <Button loading={action.isPending} onClick={() => run("summon")}>
        Panggil
      </Button>
      {props.canOperate && (
        <>
          <Button loading={action.isPending} onClick={() => run("refresh")}>
            Refresh
          </Button>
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
        </>
      )}
    </Space>
  );
}
