import { useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Card, Input, Space, Table, Tag, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { AcsDeviceRow } from "@/domain/entities";
import { useAcsDevices } from "@/application/hooks/useAcsDevices";
import { OnlineTag } from "@/presentation/components/acs/OnlineTag";
import { formatAgo, formatDbm } from "@/presentation/components/acs/acsFormat";

const columns: ColumnsType<AcsDeviceRow> = [
  {
    title: "Status",
    dataIndex: "online",
    render: (online: boolean) => <OnlineTag online={online} />,
  },
  {
    title: "Serial",
    dataIndex: "serialNumber",
    render: (serial: string, d) => (
      <Space size={4} wrap>
        {serial}
        {!d.ontId && <Tag color="orange">Belum terhubung ke ONT</Tag>}
      </Space>
    ),
  },
  { title: "Model", dataIndex: "productClass" },
  { title: "Firmware", dataIndex: "softwareVersion" },
  { title: "User PPPoE", dataIndex: "pppoeUsername" },
  {
    title: "RX",
    dataIndex: "rxDbm",
    render: (rx?: number) => formatDbm(rx),
  },
  {
    title: "Inform terakhir",
    dataIndex: "lastInformAt",
    render: (at?: string) => formatAgo(at),
  },
];

export default function AcsDevicesPage() {
  const { data: devices = [], isLoading } = useAcsDevices();
  const [search, setSearch] = useState("");
  const navigate = useNavigate();

  const shown = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return devices;
    return devices.filter(
      (d) =>
        d.serialNumber.toLowerCase().includes(q) ||
        d.pppoeUsername.toLowerCase().includes(q),
    );
  }, [devices, search]);

  const online = devices.filter((d) => d.online).length;

  return (
    <Card title="ACS">
      <Typography.Paragraph type="secondary">
        {`${devices.length} perangkat · ${online} online`}
      </Typography.Paragraph>
      <Input.Search
        allowClear
        placeholder="Cari serial atau user PPPoE"
        value={search}
        onChange={(e) => setSearch(e.target.value)}
        style={{ maxWidth: 360, marginBottom: 16 }}
      />
      <Table
        rowKey="id"
        size="middle"
        loading={isLoading}
        columns={columns}
        dataSource={shown}
        pagination={{ pageSize: 50, hideOnSinglePage: true }}
        onRow={(d) => ({
          onClick: () => navigate(`/acs/${d.id}`),
          style: { cursor: "pointer" },
        })}
      />
    </Card>
  );
}
