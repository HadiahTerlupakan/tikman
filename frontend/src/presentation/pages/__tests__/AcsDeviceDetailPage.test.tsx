import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import AcsDeviceDetailPage from "../AcsDeviceDetailPage";
import { UserRole, type AcsDeviceDetail } from "@/domain/entities";
import { useAuthStore } from "@/application/stores";

const fullSummary: AcsDeviceDetail["summary"] = {
  uptimeSeconds: 3780,
  wan: [
    {
      path: "InternetGatewayDevice.WANDevice.1.WANConnectionDevice.1.WANPPPConnection.1.",
      name: "INTERNET",
      kind: "ppp",
      status: "Connected",
      ip: "10.10.9.9",
      username: "pelanggan-001",
      vlan: "217",
      enabled: true,
      mode: "route",
      service: "INTERNET",
      nat: true,
      priority: 0,
      vlanEnabled: true,
      bind: [],
      addressing: "",
      mask: "",
      gateway: "",
      dns: [],
      mtu: 1492,
      tr069: false,
    },
  ],
  wifi: [
    {
      index: 1,
      path: "InternetGatewayDevice.LANDevice.1.WLANConfiguration.1.",
      security: "WPAand11i",
      ssid: "Contoh-WiFi",
      band: "2.4GHz",
      status: "Up",
      channel: "7",
      enabled: true,
      clients: 4,
    },
    {
      index: 2,
      path: "InternetGatewayDevice.LANDevice.1.WLANConfiguration.2.",
      security: "WPAand11i",
      ssid: "Contoh-WiFi-Mati",
      band: "2.4GHz",
      status: "Disabled",
      channel: "1",
      enabled: false,
      clients: 0,
    },
  ],
  hosts: [
    {
      hostName: "laptop-a",
      ip: "192.168.1.2",
      interface: "802.11",
      active: true,
    },
  ],
  optical: { rxDbm: -20.36, txDbm: 2.41, temperatureC: 40.43, voltageV: 3.244 },
  lanPorts: 4,
};

const state = vi.hoisted(() => ({
  detail: null as unknown,
  params: [] as unknown[],
  prefixes: [] as string[],
  mutate: vi.fn(),
}));

function makeDetail(summary = fullSummary) {
  return {
    id: "d-1",
    serialNumber: "TEST00000001",
    manufacturer: "ZTE",
    productClass: "F609",
    softwareVersion: "V6.0.10P1N12",
    state: "active",
    remoteIp: "10.12.0.50",
    lastInformAt: new Date().toISOString(),
    ontId: null,
    online: true,
    pppoeUsername: "pelanggan-001",
    dataModel: "tr098",
    crUrl: "",
    summary,
    tasks: [
      {
        id: "t-1",
        kind: "reboot",
        status: "failed",
        attempts: 3,
        faultCode: "9002",
        faultString: "Internal error",
        createdAt: new Date().toISOString(),
      },
    ],
    events: [
      {
        id: "e-1",
        events: ["2 PERIODIC"],
        remoteIp: "10.12.0.50",
        at: new Date().toISOString(),
      },
    ],
  };
}

vi.mock("@/application/hooks/useAcsDevices", () => ({
  useAcsDevice: () => ({ isLoading: false, data: state.detail }),
  useAcsParameters: (_id: string, prefix: string) => {
    state.prefixes.push(prefix);
    return { isLoading: false, data: state.params };
  },
  useAcsAction: () => ({ mutate: state.mutate, isPending: false }),
  useAcsDeleteWan: () => ({ mutate: vi.fn(), isPending: false }),
}));

function renderAs(role: UserRole) {
  useAuthStore.setState({ user: { role } } as never);
  render(
    <MemoryRouter initialEntries={["/acs/d-1"]}>
      <Routes>
        <Route path="/acs/:id" element={<AcsDeviceDetailPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("AcsDeviceDetailPage", () => {
  beforeEach(() => {
    state.detail = makeDetail();
    state.params = [];
    state.prefixes = [];
    state.mutate.mockReset();
  });

  it("summarises WAN, WiFi, hosts, optics and uptime", () => {
    renderAs(UserRole.VIEWER);
    expect(screen.getAllByText("pelanggan-001").length).toBeGreaterThan(0);
    expect(screen.getByText("Connected")).toBeInTheDocument();
    expect(screen.getByText("10.10.9.9")).toBeInTheDocument();
    const on = screen.getByText("Contoh-WiFi").closest("tr")!;
    expect(within(on).getByText("2.4GHz")).toBeInTheDocument();
    expect(within(on).getByText("7")).toBeInTheDocument();
    expect(within(on).getByText("4")).toBeInTheDocument();
    const off = screen.getByText("Contoh-WiFi-Mati").closest("tr")!;
    expect(off).toHaveStyle({ opacity: "0.45" });
    expect(screen.getByText("laptop-a")).toBeInTheDocument();
    expect(screen.getByText("-20.4 dBm")).toBeInTheDocument();
    expect(screen.getByText("2.4 dBm")).toBeInTheDocument();
    expect(screen.getByText("40.4 °C")).toBeInTheDocument();
    expect(screen.getByText("3.24 V")).toBeInTheDocument();
    expect(screen.getByText("1 jam 3 menit")).toBeInTheDocument();
  });

  it("shows tidak tersedia for an empty summary", () => {
    state.detail = makeDetail({ wan: [], wifi: [], hosts: [], lanPorts: 0 });
    renderAs(UserRole.VIEWER);
    expect(screen.getAllByText("tidak tersedia").length).toBeGreaterThanOrEqual(
      4,
    );
  });

  it("gives a viewer only Panggil", () => {
    renderAs(UserRole.VIEWER);
    expect(screen.getByRole("button", { name: "Panggil" })).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Refresh" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Reboot" }),
    ).not.toBeInTheDocument();
  });

  it("asks before a technician reboots", async () => {
    renderAs(UserRole.TECHNICIAN);
    expect(screen.getByRole("button", { name: "Panggil" })).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Refresh" }),
    ).not.toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Reboot" }));
    expect(state.mutate).not.toHaveBeenCalled();
    expect(
      await screen.findByText(
        "Reboot ONT ini? Pelanggan akan terputus ±1 menit",
      ),
    ).toBeInTheDocument();
    await userEvent.click(screen.getByRole("button", { name: "Ya, reboot" }));
    expect(state.mutate).toHaveBeenCalledWith("reboot", expect.anything());
  });

  it("says when the task waits for the next inform", async () => {
    state.mutate.mockImplementation((_a, opts) =>
      opts.onSuccess({ woken: false }),
    );
    renderAs(UserRole.VIEWER);
    await userEvent.click(screen.getByRole("button", { name: "Panggil" }));
    expect(
      await screen.findByText(
        "Tugas diantrekan; berjalan saat ONT inform berikutnya (≤5 menit)",
      ),
    ).toBeInTheDocument();
  });

  it("says when the ONT was summoned", async () => {
    state.mutate.mockImplementation((_a, opts) =>
      opts.onSuccess({ woken: true }),
    );
    renderAs(UserRole.VIEWER);
    await userEvent.click(screen.getByRole("button", { name: "Panggil" }));
    expect(
      await screen.findByText(
        "ONT dipanggil; data diperbarui dalam beberapa detik",
      ),
    ).toBeInTheDocument();
  });

  it("says a reboot is under way, not that data is coming", async () => {
    state.mutate.mockImplementation((_a, opts) =>
      opts.onSuccess({ woken: true }),
    );
    renderAs(UserRole.TECHNICIAN);
    await userEvent.click(screen.getByRole("button", { name: "Reboot" }));
    await userEvent.click(
      await screen.findByRole("button", { name: "Ya, reboot" }),
    );
    expect(
      await screen.findByText(
        "Perintah reboot dikirim; ONT kembali sekitar 1 menit",
      ),
    ).toBeInTheDocument();
  });

  it("lets an operator re-read every parameter", async () => {
    renderAs(UserRole.TECHNICIAN);
    await userEvent.click(screen.getByRole("tab", { name: "Parameter" }));
    await userEvent.click(
      await screen.findByRole("button", { name: "Baca ulang semua parameter" }),
    );
    expect(state.mutate).toHaveBeenCalledWith("refresh", expect.anything());
  });

  it("hides the full re-read from a viewer", async () => {
    renderAs(UserRole.VIEWER);
    await userEvent.click(screen.getByRole("tab", { name: "Parameter" }));
    await screen.findByPlaceholderText(
      "Awalan path, mis. InternetGatewayDevice.LANDevice.",
    );
    expect(
      screen.queryByRole("button", { name: "Baca ulang semua parameter" }),
    ).not.toBeInTheDocument();
  });

  it("lists tasks with their fault and recent informs", async () => {
    renderAs(UserRole.VIEWER);
    await userEvent.click(screen.getByRole("tab", { name: "Tugas & Riwayat" }));
    const row = (await screen.findByText("reboot")).closest("tr")!;
    expect(within(row).getByText("failed")).toBeInTheDocument();
    expect(within(row).getByText("3")).toBeInTheDocument();
    expect(within(row).getByText(/9002/)).toBeInTheDocument();
    expect(within(row).getByText(/Internal error/)).toBeInTheDocument();
    expect(screen.getByText("2 PERIODIC")).toBeInTheDocument();
  });

  it("queries parameters by prefix and hides secrets", async () => {
    state.params = [
      {
        path: "InternetGatewayDevice.X.SSID",
        value: "Contoh",
        type: "xsd:string",
        secret: false,
        updatedAt: "",
      },
      {
        path: "InternetGatewayDevice.X.KeyPassphrase",
        value: "",
        type: "xsd:string",
        secret: true,
        updatedAt: "",
      },
    ];
    renderAs(UserRole.VIEWER);
    await userEvent.click(screen.getByRole("tab", { name: "Parameter" }));
    const input = await screen.findByPlaceholderText(
      "Awalan path, mis. InternetGatewayDevice.LANDevice.",
    );
    await userEvent.clear(input);
    await userEvent.type(input, "InternetGatewayDevice.X.{Enter}");
    expect(state.prefixes).toContain("InternetGatewayDevice.X.");
    const secret = screen
      .getByText("InternetGatewayDevice.X.KeyPassphrase")
      .closest("tr")!;
    expect(within(secret).getByText("••••")).toBeInTheDocument();
  });
});
