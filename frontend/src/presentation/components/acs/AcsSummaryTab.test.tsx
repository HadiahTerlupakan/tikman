import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { AcsSummary } from "@/domain/entities";
import { AcsSummaryTab } from "./AcsSummaryTab";

const m = vi.hoisted(() => ({ wifi: vi.fn(), pppoe: vi.fn() }));

vi.mock("@/application/hooks/useAcsDevices", () => ({
  useAcsSetWifi: () => ({ mutate: m.wifi, isPending: false }),
  useAcsSetPppoe: () => ({ mutate: m.pppoe, isPending: false }),
}));

const wlan = "InternetGatewayDevice.LANDevice.1.WLANConfiguration.";
const summary: AcsSummary = {
  wan: [
    {
      path: "InternetGatewayDevice.WANDevice.1.WANConnectionDevice.1.WANPPPConnection.2.",
      name: "INTERNET",
      kind: "ppp",
      status: "Connected",
      ip: "10.10.9.9",
      username: "pelanggan-001",
      vlan: "217",
    },
  ],
  wifi: [
    {
      index: 1,
      path: wlan + "1.",
      ssid: "Contoh-WiFi",
      security: "WPAand11i",
      band: "2.4GHz",
      status: "Up",
      channel: "7",
      enabled: true,
      clients: 4,
    },
    {
      index: 2,
      path: wlan + "2.",
      ssid: "Terbuka",
      security: "Basic",
      band: "2.4GHz",
      status: "Up",
      channel: "7",
      enabled: true,
      clients: 0,
    },
  ],
  hosts: [],
};

function renderTab(canOperate: boolean) {
  render(
    <AcsSummaryTab summary={summary} deviceId="d-1" canOperate={canOperate} />,
  );
}

async function openWifi(ssid: string) {
  const row = screen.getByText(ssid).closest("tr")!;
  await userEvent.click(within(row).getByRole("button", { name: "Ubah" }));
  return screen.findByRole("dialog");
}

describe("AcsSummaryTab changes", () => {
  it("saving PPPoE unchanged sends nothing, since a write drops the line", async () => {
    m.pppoe.mockReset();
    renderTab(true);
    await userEvent.click(screen.getByRole("button", { name: "Ubah PPPoE" }));
    const dialog = await screen.findByRole("dialog");
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Simpan" }),
    );
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(m.pppoe).not.toHaveBeenCalled();
  });

  it("offers no PPPoE change on the TR069 connection", () => {
    const tr069 = {
      ...summary.wan[0],
      path: "x.WANPPPConnection.1.",
      name: "1_TR069_R_VID_1012",
    };
    render(
      <AcsSummaryTab
        summary={{ ...summary, wan: [tr069] }}
        deviceId="d-1"
        canOperate
      />,
    );
    expect(
      screen.queryByRole("button", { name: "Ubah PPPoE" }),
    ).not.toBeInTheDocument();
  });

  beforeEach(() => {
    m.wifi.mockReset();
    m.pppoe.mockReset();
  });

  it("offers no change buttons to a viewer", () => {
    renderTab(false);
    expect(
      screen.queryByRole("button", { name: "Ubah" }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Ubah PPPoE" }),
    ).not.toBeInTheDocument();
  });

  it("sends only the WiFi fields that changed", async () => {
    renderTab(true);
    const dialog = await openWifi("Contoh-WiFi");
    const ssid = within(dialog).getByLabelText("Nama WiFi (SSID)");
    await userEvent.clear(ssid);
    await userEvent.type(ssid, "Rumah-Baru");
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Simpan" }),
    );
    expect(m.wifi).toHaveBeenCalledWith(
      { index: 1, change: { ssid: "Rumah-Baru" } },
      expect.anything(),
    );
  });

  it("sends a new WiFi password when one is typed", async () => {
    renderTab(true);
    const dialog = await openWifi("Contoh-WiFi");
    await userEvent.type(
      within(dialog).getByLabelText("Password baru"),
      "kunci-baru-123",
    );
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Simpan" }),
    );
    expect(m.wifi).toHaveBeenCalledWith(
      { index: 1, change: { password: "kunci-baru-123" } },
      expect.anything(),
    );
  });

  it("refuses a WiFi password shorter than 8 before sending", async () => {
    renderTab(true);
    const dialog = await openWifi("Contoh-WiFi");
    await userEvent.type(
      within(dialog).getByLabelText("Password baru"),
      "pendek",
    );
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Simpan" }),
    );
    expect(
      await within(dialog).findByText("8–63 karakter"),
    ).toBeInTheDocument();
    expect(m.wifi).not.toHaveBeenCalled();
  });

  it("locks the password of an open SSID", async () => {
    renderTab(true);
    const dialog = await openWifi("Terbuka");
    expect(within(dialog).getByLabelText("Password baru")).toBeDisabled();
  });

  it("warns, then sends the new PPPoE account", async () => {
    renderTab(true);
    await userEvent.click(screen.getByRole("button", { name: "Ubah PPPoE" }));
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(/Pelanggan terputus/)).toBeInTheDocument();
    const user = within(dialog).getByLabelText("User PPPoE");
    expect(user).toHaveValue("pelanggan-001");
    await userEvent.clear(user);
    await userEvent.type(user, "pelanggan-002");
    await userEvent.type(
      within(dialog).getByLabelText("Password PPPoE"),
      "rahasia",
    );
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Simpan" }),
    );
    expect(m.pppoe).toHaveBeenCalledWith(
      {
        path: "InternetGatewayDevice.WANDevice.1.WANConnectionDevice.1.WANPPPConnection.2.",
        username: "pelanggan-002",
        password: "rahasia",
      },
      expect.anything(),
    );
  });
});
