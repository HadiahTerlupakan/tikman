import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import AcsDevicesPage from "../AcsDevicesPage";

const now = new Date().toISOString();

const devices = [
  {
    id: "d-1",
    serialNumber: "TEST00000001",
    manufacturer: "ZTE",
    productClass: "F609",
    softwareVersion: "V6.0.10P1N12",
    state: "active",
    remoteIp: "10.12.0.50",
    lastInformAt: now,
    ontId: "ont-1",
    online: true,
    pppoeUsername: "pelanggan-001",
    rxDbm: -20.36,
  },
  {
    id: "d-2",
    serialNumber: "TEST00000002",
    manufacturer: "ZTE",
    productClass: "F670",
    softwareVersion: "V9.0",
    state: "active",
    remoteIp: "10.12.0.51",
    lastInformAt: now,
    ontId: null,
    online: false,
    pppoeUsername: "pelanggan-002",
  },
];

vi.mock("@/application/hooks/useAcsDevices", () => ({
  useAcsDevices: () => ({ isLoading: false, data: devices }),
}));

function renderPage() {
  render(
    <MemoryRouter initialEntries={["/acs"]}>
      <Routes>
        <Route path="/acs" element={<AcsDevicesPage />} />
        <Route path="/acs/:id" element={<div>detail page</div>} />
      </Routes>
    </MemoryRouter>,
  );
}

describe("AcsDevicesPage", () => {
  beforeEach(() => vi.clearAllMocks());

  it("lists each device with its columns and status", () => {
    renderPage();
    const row = screen.getByText("TEST00000001").closest("tr")!;
    expect(within(row).getByText("F609")).toBeInTheDocument();
    expect(within(row).getByText("V6.0.10P1N12")).toBeInTheDocument();
    expect(within(row).getByText("pelanggan-001")).toBeInTheDocument();
    expect(within(row).getByText("-20.4 dBm")).toBeInTheDocument();
    expect(within(row).getByText("Online")).toBeInTheDocument();
    const offline = screen.getByText("TEST00000002").closest("tr")!;
    expect(within(offline).getByText("Offline")).toBeInTheDocument();
    expect(screen.getByText("2 perangkat · 1 online")).toBeInTheDocument();
  });

  it("tags a device not linked to an ONT", () => {
    renderPage();
    const row = screen.getByText("TEST00000002").closest("tr")!;
    expect(within(row).getByText("Belum terhubung ke ONT")).toBeInTheDocument();
    const linked = screen.getByText("TEST00000001").closest("tr")!;
    expect(
      within(linked).queryByText("Belum terhubung ke ONT"),
    ).not.toBeInTheDocument();
  });

  it("filters by serial or PPPoE username", async () => {
    renderPage();
    const search = screen.getByPlaceholderText("Cari serial atau user PPPoE");
    await userEvent.type(search, "pelanggan-002");
    expect(screen.queryByText("TEST00000001")).not.toBeInTheDocument();
    expect(screen.getByText("TEST00000002")).toBeInTheDocument();
    await userEvent.clear(search);
    await userEvent.type(search, "test00000001");
    expect(screen.getByText("TEST00000001")).toBeInTheDocument();
    expect(screen.queryByText("TEST00000002")).not.toBeInTheDocument();
  });

  it("opens the detail page on a row click", async () => {
    renderPage();
    await userEvent.click(screen.getByText("TEST00000001"));
    expect(screen.getByText("detail page")).toBeInTheDocument();
  });
});
