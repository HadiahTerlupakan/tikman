import { Space, Table, Tag, Typography } from "antd";
import type { AcsEvent, AcsTask } from "@/domain/entities";
import { formatTime } from "./acsFormat";

const statusColor: Record<AcsTask["status"], string> = {
  queued: "blue",
  sent: "gold",
  done: "green",
  failed: "red",
  expired: "default",
};

const taskColumns = [
  { title: "Jenis", dataIndex: "kind" },
  {
    title: "Status",
    dataIndex: "status",
    render: (s: AcsTask["status"]) => <Tag color={statusColor[s]}>{s}</Tag>,
  },
  { title: "Percobaan", dataIndex: "attempts" },
  {
    title: "Fault",
    render: (_: unknown, t: AcsTask) =>
      t.faultCode ? `${t.faultCode} ${t.faultString ?? ""}` : "—",
  },
  {
    title: "Dibuat",
    dataIndex: "createdAt",
    render: (at: string) => formatTime(at),
  },
  {
    title: "Selesai",
    dataIndex: "doneAt",
    render: (at?: string) => formatTime(at),
  },
];

const eventColumns = [
  { title: "Waktu", dataIndex: "at", render: (at: string) => formatTime(at) },
  {
    title: "Event",
    dataIndex: "events",
    render: (events: string[]) => (events ?? []).join(", "),
  },
  { title: "IP", dataIndex: "remoteIp" },
];

export function AcsTasksTab(props: { tasks: AcsTask[]; events: AcsEvent[] }) {
  return (
    <Space direction="vertical" size="large" style={{ width: "100%" }}>
      <Table<AcsTask>
        rowKey="id"
        size="small"
        pagination={false}
        columns={taskColumns}
        dataSource={props.tasks}
      />
      <Typography.Title level={5}>Inform terakhir</Typography.Title>
      <Table<AcsEvent>
        rowKey="id"
        size="small"
        pagination={false}
        columns={eventColumns}
        dataSource={props.events}
      />
    </Space>
  );
}
