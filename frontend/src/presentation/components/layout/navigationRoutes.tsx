import {
  DashboardOutlined,
  EnvironmentOutlined,
  ApiOutlined,
  UserOutlined,
  MonitorOutlined,
  BarChartOutlined,
  QuestionCircleOutlined,
  WarningOutlined,
  FileTextOutlined,
  CloudServerOutlined,
  SettingOutlined,
  MessageOutlined,
  LineChartOutlined,
  NodeIndexOutlined,
  ClusterOutlined,
  TeamOutlined,
  PictureOutlined,
  PartitionOutlined,
  WifiOutlined,
} from "@ant-design/icons";
import type { ReactNode } from "react";
import { UserRole } from "@/domain/entities";

export interface NavigationRoute {
  path: string;
  name: string;
  icon: ReactNode;
}

// The menu lives outside AppLayout so it can be asserted on directly. A page
// that is reachable by URL but missing here is invisible to the operator, and
// that is not something rendering the layout in a test reliably catches.
export function buildNavigationRoutes(role?: UserRole): NavigationRoute[] {
  return [
    { path: "/", name: "Dashboard", icon: <DashboardOutlined /> },
    { path: "/sites", name: "Sites", icon: <EnvironmentOutlined /> },
    {
      path: "/network-map",
      name: "Peta Jaringan",
      icon: <NodeIndexOutlined />,
    },
    { path: "/olts", name: "OLTs", icon: <ApiOutlined /> },
    { path: "/onts", name: "ONT Monitoring", icon: <MonitorOutlined /> },
    { path: "/acs", name: "ACS", icon: <WifiOutlined /> },
    {
      path: "/onts/troubled",
      name: "Pelanggan Bermasalah",
      icon: <WarningOutlined />,
    },
    {
      path: "/unconfigured-onus",
      name: "Unconfigured ONU",
      icon: <QuestionCircleOutlined />,
    },
    {
      path: "/config-templates",
      name: "Config Templates",
      icon: <FileTextOutlined />,
    },
    { path: "/graphs", name: "Graphs", icon: <BarChartOutlined /> },
    { path: "/vpn", name: "VPN", icon: <CloudServerOutlined /> },
    { path: "/routers", name: "MikroTik", icon: <ClusterOutlined /> },
    { path: "/switches", name: "Switch", icon: <PartitionOutlined /> },
    // Every route under /api/v1/cs turns a viewer away, so showing them the
    // inbox only offers a page that answers 403 on every request it makes.
    // Groups and the report sit beside it rather than under /cs: ProLayout
    // matches a menu path by prefix, so a page at /cs/... would light up
    // "CS Inbox" too.
    ...(role === UserRole.VIEWER
      ? []
      : [
          { path: "/cs", name: "CS Inbox", icon: <MessageOutlined /> },
          { path: "/cs-groups", name: "Grup WA", icon: <TeamOutlined /> },
          {
            path: "/cs-performance",
            name: "Kinerja CS",
            icon: <LineChartOutlined />,
          },
        ]),
    ...(role === UserRole.ADMIN
      ? [
          { path: "/users", name: "Users", icon: <UserOutlined /> },
          { path: "/settings", name: "Settings", icon: <SettingOutlined /> },
          {
            path: "/graph-reports",
            name: "Laporan Grafik Harian",
            icon: <PictureOutlined />,
          },
        ]
      : []),
  ];
}
