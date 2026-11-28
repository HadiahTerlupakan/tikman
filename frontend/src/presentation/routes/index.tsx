import { Suspense, lazy } from "react";
import { createBrowserRouter, Navigate } from "react-router-dom";
import { Spin } from "antd";
import { ProtectedRoute } from "./ProtectedRoute";
import { AppLayout } from "../components/layout";
import LoginPage from "../pages/Login";
import DashboardPage from "../pages/Dashboard";
import UsersPage from "../pages/Users";
import SitesPage from "../pages/Sites";
import OltsPage from "../pages/Olts";
import OltConfigurationPage from "../pages/OltConfigurationPage";
import OntsPage from "../pages/OntListPage";
import UnconfiguredOnusPage from "../pages/UnconfiguredOnusPage";
import TroubledOntsPage from "../pages/TroubledOntsPage";
import ConfigTemplatesPage from "../pages/ConfigTemplatesPage";
import CsInboxPage from "../pages/CsInboxPage";
import CsGroupsPage from "../pages/CsGroupsPage";
import VpnPage from "../pages/VpnPage";
import RoutersPage from "../pages/RoutersPage";
import SwitchesPage from "../pages/SwitchesPage";
import SwitchDetailPage from "../pages/SwitchDetailPage";
import SettingsPage from "../pages/SettingsPage";
import GraphReportsPage from "../pages/GraphReportsPage";
import NotFoundPage from "../pages/NotFound";

// Graphs and Kinerja CS are the routes that pull in recharts, so they load on
// demand to keep the charting library out of the initial bundle.
const GraphsPage = lazy(() =>
  import("../pages/GraphsPage").then((m) => ({ default: m.GraphsPage })),
);
const CsPerformancePage = lazy(() =>
  import("../pages/CsPerformancePage").then((m) => ({
    default: m.CsPerformancePage,
  })),
);
const NetworkMapPage = lazy(() =>
  import("../pages/NetworkMapPage").then((m) => ({
    default: m.NetworkMapPage,
  })),
);
const RouterDetailPage = lazy(() =>
  import("../pages/RouterDetailPage").then((m) => ({
    default: m.RouterDetailPage,
  })),
);

const AcsDevicesPage = lazy(() => import("../pages/AcsDevicesPage"));
const AcsDeviceDetailPage = lazy(() => import("../pages/AcsDeviceDetailPage"));

export const router = createBrowserRouter([
  {
    path: "/login",
    element: <LoginPage />,
  },
  {
    path: "/",
    element: <ProtectedRoute />,
    children: [
      {
        element: <AppLayout />,
        children: [
          {
            index: true,
            element: <DashboardPage />,
          },
          {
            path: "users",
            element: <UsersPage />,
          },
          {
            path: "sites",
            element: <SitesPage />,
          },
          {
            path: "olts",
            element: <OltsPage />,
          },
          {
            path: "olts/:id/configuration",
            element: <OltConfigurationPage />,
          },
          {
            path: "onts",
            element: <OntsPage />,
          },
          {
            path: "onts/troubled",
            element: <TroubledOntsPage />,
          },
          {
            path: "unconfigured-onus",
            element: <UnconfiguredOnusPage />,
          },
          {
            path: "config-templates",
            element: <ConfigTemplatesPage />,
          },
          {
            path: "cs",
            element: <CsInboxPage />,
          },
          {
            path: "cs-groups",
            element: <CsGroupsPage />,
          },
          {
            path: "cs-performance",
            element: (
              <Suspense
                fallback={
                  <div style={{ padding: 24, textAlign: "center" }}>
                    <Spin />
                  </div>
                }
              >
                <CsPerformancePage />
              </Suspense>
            ),
          },
          {
            path: "vpn",
            element: <VpnPage />,
          },
          {
            path: "acs",
            element: (
              <Suspense
                fallback={
                  <div style={{ padding: 24, textAlign: "center" }}>
                    <Spin />
                  </div>
                }
              >
                <AcsDevicesPage />
              </Suspense>
            ),
          },
          {
            path: "acs/:id",
            element: (
              <Suspense
                fallback={
                  <div style={{ padding: 24, textAlign: "center" }}>
                    <Spin />
                  </div>
                }
              >
                <AcsDeviceDetailPage />
              </Suspense>
            ),
          },
          {
            path: "routers",
            element: <RoutersPage />,
          },
          {
            path: "routers/:id",
            element: (
              <Suspense
                fallback={
                  <div style={{ padding: 24, textAlign: "center" }}>
                    <Spin />
                  </div>
                }
              >
                <RouterDetailPage />
              </Suspense>
            ),
          },
          {
            path: "switches",
            element: <SwitchesPage />,
          },
          {
            path: "switches/:id",
            element: <SwitchDetailPage />,
          },
          {
            path: "settings",
            element: <SettingsPage />,
          },
          {
            path: "graph-reports",
            element: <GraphReportsPage />,
          },
          {
            path: "graphs",
            element: (
              <Suspense
                fallback={
                  <div style={{ padding: 24, textAlign: "center" }}>
                    <Spin />
                  </div>
                }
              >
                <GraphsPage />
              </Suspense>
            ),
          },
          {
            path: "network-map",
            element: (
              <Suspense
                fallback={
                  <div style={{ padding: 24, textAlign: "center" }}>
                    <Spin />
                  </div>
                }
              >
                <NetworkMapPage />
              </Suspense>
            ),
          },
        ],
      },
    ],
  },
  {
    path: "/404",
    element: <NotFoundPage />,
  },
  {
    path: "*",
    element: <Navigate to="/404" replace />,
  },
]);
