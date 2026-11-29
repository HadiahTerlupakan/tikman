import { useState } from "react";
import { Button, Card, Col, Descriptions, Row, Table, Typography } from "antd";
import type { AcsSummary, AcsWan, AcsWifi } from "@/domain/entities";
import { AcsPppoeModal } from "./AcsPppoeModal";
import { AcsWifiModal } from "./AcsWifiModal";
import { NOT_AVAILABLE, formatDbm } from "./acsFormat";

function Empty() {
  return <Typography.Text type="secondary">{NOT_AVAILABLE}</Typography.Text>;
}

function fixed(v: number | undefined, digits: number, unit: string) {
  return v === undefined || v === null ? "—" : `${v.toFixed(digits)} ${unit}`;
}

const wifiColumns = [
  { title: "SSID", dataIndex: "ssid" },
  { title: "Band", dataIndex: "band" },
  { title: "Channel", dataIndex: "channel" },
  { title: "Status", dataIndex: "status" },
  { title: "Klien", dataIndex: "clients" },
];

const hostColumns = [
  { title: "Nama", dataIndex: "hostName" },
  { title: "IP", dataIndex: "ip" },
  { title: "Antarmuka", dataIndex: "interface" },
];

export function AcsSummaryTab(props: {
  summary: AcsSummary;
  deviceId: string;
  canOperate: boolean;
}) {
  const { summary, deviceId, canOperate } = props;
  const { wan, wifi, hosts, optical } = summary;
  const [editWifi, setEditWifi] = useState<AcsWifi | null>(null);
  const [editWan, setEditWan] = useState<AcsWan | null>(null);
  const columns = canOperate
    ? [
        ...wifiColumns,
        {
          title: "",
          key: "edit",
          render: (_: unknown, w: AcsWifi) => (
            <Button size="small" onClick={() => setEditWifi(w)}>
              Ubah
            </Button>
          ),
        },
      ]
    : wifiColumns;
  return (
    <>
      <Row gutter={[16, 16]}>
        <Col xs={24} lg={12}>
          <Card size="small" title="WAN">
            {wan.length === 0 ? (
              <Empty />
            ) : (
              wan.map((w) => (
                <Descriptions
                  key={w.path}
                  size="small"
                  column={1}
                  title={w.name || w.kind.toUpperCase()}
                  extra={
                    canOperate &&
                    w.kind === "ppp" &&
                    w.username &&
                    !/TR069/i.test(w.name) && (
                      <Button size="small" onClick={() => setEditWan(w)}>
                        Ubah PPPoE
                      </Button>
                    )
                  }
                >
                  {w.username && (
                    <Descriptions.Item label="User PPPoE">
                      {w.username}
                    </Descriptions.Item>
                  )}
                  <Descriptions.Item label="Status">
                    {w.status}
                  </Descriptions.Item>
                  <Descriptions.Item label="IP">
                    {w.ip || "—"}
                  </Descriptions.Item>
                  <Descriptions.Item label="VLAN">
                    {w.vlan || "—"}
                  </Descriptions.Item>
                </Descriptions>
              ))
            )}
          </Card>
        </Col>
        <Col xs={24} lg={12}>
          <Card size="small" title="Optik">
            {!optical ? (
              <Empty />
            ) : (
              <Descriptions size="small" column={2}>
                <Descriptions.Item label="RX">
                  {formatDbm(optical.rxDbm)}
                </Descriptions.Item>
                <Descriptions.Item label="TX">
                  {formatDbm(optical.txDbm)}
                </Descriptions.Item>
                <Descriptions.Item label="Suhu">
                  {fixed(optical.temperatureC, 1, "°C")}
                </Descriptions.Item>
                <Descriptions.Item label="Tegangan">
                  {fixed(optical.voltageV, 2, "V")}
                </Descriptions.Item>
              </Descriptions>
            )}
          </Card>
        </Col>
        <Col xs={24} lg={12}>
          <Card size="small" title="WiFi">
            {wifi.length === 0 ? (
              <Empty />
            ) : (
              <Table<AcsWifi>
                rowKey="index"
                size="small"
                pagination={false}
                columns={columns}
                dataSource={wifi}
                onRow={(w) => ({ style: w.enabled ? {} : { opacity: 0.45 } })}
              />
            )}
          </Card>
        </Col>
        <Col xs={24} lg={12}>
          <Card size="small" title="Perangkat LAN">
            {hosts.length === 0 ? (
              <Empty />
            ) : (
              <Table
                rowKey={(h) => `${h.ip}-${h.hostName}`}
                size="small"
                pagination={false}
                columns={hostColumns}
                dataSource={hosts}
              />
            )}
          </Card>
        </Col>
      </Row>
      {editWifi && (
        <AcsWifiModal
          deviceId={deviceId}
          wifi={editWifi}
          onClose={() => setEditWifi(null)}
        />
      )}
      {editWan && (
        <AcsPppoeModal
          deviceId={deviceId}
          wan={editWan}
          onClose={() => setEditWan(null)}
        />
      )}
    </>
  );
}
