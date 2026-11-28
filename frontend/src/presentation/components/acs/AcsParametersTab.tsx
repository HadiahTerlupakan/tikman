import { useState } from "react";
import { Input, Table, Typography } from "antd";
import type { AcsParameter } from "@/domain/entities";
import { useAcsParameters } from "@/application/hooks/useAcsDevices";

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

export function AcsParametersTab({ deviceId }: { deviceId: string }) {
  const [prefix, setPrefix] = useState("");
  const { data = [], isLoading } = useAcsParameters(deviceId, prefix);
  return (
    <>
      <Input.Search
        allowClear
        defaultValue={prefix}
        placeholder="Awalan path, mis. InternetGatewayDevice.LANDevice."
        onSearch={(v) => setPrefix(v.trim())}
        style={{ maxWidth: 520, marginBottom: 16 }}
      />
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
