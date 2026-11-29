import { useState } from "react";
import { Button, Input, Space, Table, Typography } from "antd";
import type { AcsActionResult, AcsParameter } from "@/domain/entities";
import {
  useAcsAction,
  useAcsParameters,
} from "@/application/hooks/useAcsDevices";
import { announceError, announceResult } from "./announceResult";

const columns = [
  {
    title: "Path",
    dataIndex: "path",
    render: (p: string) => (
      <Typography.Text code style={{ fontSize: 12 }}>
        {p}
      </Typography.Text>
    ),
  },
  {
    title: "Nilai",
    dataIndex: "value",
    render: (v: string, p: AcsParameter) => (p.secret ? "••••" : v),
  },
  { title: "Tipe", dataIndex: "type" },
  {
    title: "Bisa diubah",
    dataIndex: "writable",
    render: (w?: boolean) => (w === undefined ? "—" : w ? "ya" : "tidak"),
  },
];

export function AcsParametersTab(props: {
  deviceId: string;
  canOperate: boolean;
}) {
  const [prefix, setPrefix] = useState("");
  const { data = [], isLoading } = useAcsParameters(props.deviceId, prefix);
  const action = useAcsAction(props.deviceId);
  const refresh = () =>
    action.mutate("refresh", {
      onSuccess: (res: AcsActionResult) =>
        announceResult(res, "Membaca ulang semua parameter"),
      onError: announceError,
    });
  return (
    <>
      <Space wrap style={{ marginBottom: 16 }}>
        <Input.Search
          allowClear
          defaultValue={prefix}
          placeholder="Awalan path, mis. InternetGatewayDevice.LANDevice."
          onSearch={(v) => setPrefix(v.trim())}
          style={{ width: 520, maxWidth: "100%" }}
        />
        {props.canOperate && (
          <Button loading={action.isPending} onClick={refresh}>
            Baca ulang semua parameter
          </Button>
        )}
      </Space>
      <Table<AcsParameter>
        rowKey="path"
        size="small"
        loading={isLoading}
        columns={columns}
        dataSource={data}
        pagination={{ pageSize: 100, hideOnSinglePage: true }}
      />
    </>
  );
}
