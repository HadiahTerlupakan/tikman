import { useState, type ReactNode } from "react";
import {
  Button,
  Card,
  Descriptions,
  Popconfirm,
  Space,
  Typography,
} from "antd";
import type { AcsSummary, AcsWan } from "@/domain/entities";
import { useAcsDeleteWan } from "@/application/hooks/useAcsDevices";
import { AcsWanModal } from "./AcsWanModal";
import { announceError, announceResult } from "./announceResult";
import { NOT_AVAILABLE } from "./acsFormat";

const MODE_LABEL: Record<string, string> = { route: "Route", bridge: "Bridge" };

function WanActions(props: {
  wan: AcsWan;
  onEdit: () => void;
  onDelete: () => void;
}) {
  return (
    <Space>
      <Button size="small" onClick={props.onEdit}>
        Ubah
      </Button>
      <Popconfirm
        title={`Hapus koneksi ${props.wan.name}? Layanan di koneksi ini akan putus`}
        okText="Ya, hapus"
        cancelText="Batal"
        okButtonProps={{ danger: true }}
        onConfirm={props.onDelete}
      >
        <Button size="small" danger>
          Hapus
        </Button>
      </Popconfirm>
    </Space>
  );
}

function WanDetails(props: { wan: AcsWan; extra: ReactNode }) {
  const w = props.wan;
  return (
    <Descriptions
      size="small"
      column={1}
      title={w.name || w.kind.toUpperCase()}
      extra={props.extra}
    >
      {w.username && (
        <Descriptions.Item label="User PPPoE">{w.username}</Descriptions.Item>
      )}
      <Descriptions.Item label="Status">{w.status}</Descriptions.Item>
      <Descriptions.Item label="Mode">
        {MODE_LABEL[w.mode] ?? (w.mode || "—")}
      </Descriptions.Item>
      <Descriptions.Item label="Layanan">{w.service || "—"}</Descriptions.Item>
      <Descriptions.Item label="NAT">
        {w.nat ? "Ya" : "Tidak"}
      </Descriptions.Item>
      <Descriptions.Item label="IP">{w.ip || "—"}</Descriptions.Item>
      <Descriptions.Item label="VLAN">{w.vlan || "—"}</Descriptions.Item>
      <Descriptions.Item label="Port">
        {w.bind.length ? w.bind.join(", ") : "—"}
      </Descriptions.Item>
    </Descriptions>
  );
}

export function AcsWanCard(props: {
  summary: AcsSummary;
  deviceId: string;
  canOperate: boolean;
}) {
  const { summary, deviceId, canOperate } = props;
  // null: closed; undefined inside the open state: adding.
  const [form, setForm] = useState<{ wan?: AcsWan } | null>(null);
  const remove = useAcsDeleteWan(deviceId);

  const confirmDelete = (path: string) =>
    remove.mutate(path, {
      onSuccess: (res) => announceResult(res, "Koneksi dihapus dari ONT"),
      onError: announceError,
    });

  return (
    <Card
      size="small"
      title="WAN"
      extra={
        canOperate && (
          <Button size="small" onClick={() => setForm({})}>
            Tambah koneksi
          </Button>
        )
      }
    >
      {summary.wan.length === 0 ? (
        <Typography.Text type="secondary">{NOT_AVAILABLE}</Typography.Text>
      ) : (
        summary.wan.map((w) => (
          <WanDetails
            key={w.path}
            wan={w}
            extra={
              canOperate &&
              !w.tr069 && (
                <WanActions
                  wan={w}
                  onEdit={() => setForm({ wan: w })}
                  onDelete={() => confirmDelete(w.path)}
                />
              )
            }
          />
        ))
      )}
      {form && (
        <AcsWanModal
          deviceId={deviceId}
          summary={summary}
          wan={form.wan}
          onClose={() => setForm(null)}
        />
      )}
    </Card>
  );
}
