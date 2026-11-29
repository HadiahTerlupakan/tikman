import { useParams } from "react-router-dom";
import { Card, Descriptions, Spin, Tabs, Tag } from "antd";
import { UserRole } from "@/domain/entities";
import { useAuthStore } from "@/application/stores";
import { useAcsDevice } from "@/application/hooks/useAcsDevices";
import { AcsActions } from "@/presentation/components/acs/AcsActions";
import { AcsParametersTab } from "@/presentation/components/acs/AcsParametersTab";
import { AcsSummaryTab } from "@/presentation/components/acs/AcsSummaryTab";
import { AcsTasksTab } from "@/presentation/components/acs/AcsTasksTab";
import { OnlineTag } from "@/presentation/components/acs/OnlineTag";
import {
  formatAgo,
  formatUptime,
} from "@/presentation/components/acs/acsFormat";

const OPERATORS = [UserRole.ADMIN, UserRole.TECHNICIAN];

export default function AcsDeviceDetailPage() {
  const { id = "" } = useParams();
  const { data: device, isLoading } = useAcsDevice(id);
  const role = useAuthStore((state) => state.user?.role);
  const canOperate = role !== undefined && OPERATORS.includes(role);

  if (!device) {
    return <Spin spinning={isLoading} style={{ width: "100%", padding: 24 }} />;
  }

  return (
    <Card
      title={device.serialNumber}
      extra={<AcsActions deviceId={id} canOperate={canOperate} />}
    >
      <Descriptions size="small" column={{ xs: 1, md: 3 }}>
        <Descriptions.Item label="Status">
          <OnlineTag online={device.online} />
          {device.state !== "active" && <Tag color="red">{device.state}</Tag>}
        </Descriptions.Item>
        <Descriptions.Item label="Model">
          {`${device.manufacturer} ${device.productClass}`}
        </Descriptions.Item>
        <Descriptions.Item label="Firmware">
          {device.softwareVersion}
        </Descriptions.Item>
        <Descriptions.Item label="IP">{device.remoteIp}</Descriptions.Item>
        <Descriptions.Item label="Inform terakhir">
          {formatAgo(device.lastInformAt)}
        </Descriptions.Item>
        <Descriptions.Item label="Uptime">
          {formatUptime(device.summary.uptimeSeconds)}
        </Descriptions.Item>
        <Descriptions.Item label="ONT">
          {device.ontId ? (
            "Terhubung"
          ) : (
            <Tag color="orange">Belum terhubung ke ONT</Tag>
          )}
        </Descriptions.Item>
      </Descriptions>
      <Tabs
        items={[
          {
            key: "summary",
            label: "Ringkasan",
            children: (
              <AcsSummaryTab
                summary={device.summary}
                deviceId={id}
                canOperate={canOperate}
              />
            ),
          },
          {
            key: "tasks",
            label: "Tugas & Riwayat",
            children: (
              <AcsTasksTab tasks={device.tasks} events={device.events} />
            ),
          },
          {
            key: "parameters",
            label: "Parameter",
            children: (
              <AcsParametersTab deviceId={id} canOperate={canOperate} />
            ),
          },
        ]}
      />
    </Card>
  );
}
