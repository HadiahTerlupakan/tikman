import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { AcsSummary, AcsWan } from "@/domain/entities";
import { AcsSummaryTab } from "./AcsSummaryTab";

const m = vi.hoisted(() => ({
  wifi: vi.fn(),
  add: vi.fn(),
  update: vi.fn(),
  remove: vi.fn(),
}));

vi.mock("@/application/hooks/useAcsDevices", () => ({
  useAcsSetWifi: () => ({ mutate: m.wifi, isPending: false }),
  useAcsAddWan: () => ({ mutate: m.add, isPending: false }),
  useAcsUpdateWan: () => ({ mutate: m.update, isPending: false }),
  useAcsDeleteWan: () => ({ mutate: m.remove, isPending: false }),
}));

const wanBase = "InternetGatewayDevice.WANDevice.1.WANConnectionDevice.1.";
const pppPath = wanBase + "WANPPPConnection.2.";
const tr069: AcsWan = {
  path: wanBase + "WANIPConnection.1.",
  name: "1_TR069_R_VID_1012",
  kind: "ip",
  status: "Connected",
  ip: "10.12.0.50",
  username: "",
  vlan: "1012",
  enabled: true,
  mode: "route",
  service: "VoIP_TR069",
  nat: false,
  priority: 0,
  vlanEnabled: true,
  bind: [],
  addressing: "dhcp",
  mask: "255.255.255.0",
  gateway: "10.12.0.1",
  dns: [],
  mtu: 1500,
  tr069: true,
};
const ppp: AcsWan = {
  path: pppPath,
  name: "PPP",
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
  bind: ["LAN1"],
  addressing: "",
  mask: "",
  gateway: "",
  dns: ["8.8.8.8"],
  mtu: 1492,
  tr069: false,
};

const wlan = "InternetGatewayDevice.LANDevice.1.WLANConfiguration.";
const summary: AcsSummary = {
  lanPorts: 4,
  wan: [tr069, ppp],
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

function renderTab(canOperate: boolean, s: AcsSummary = summary) {
  render(<AcsSummaryTab summary={s} deviceId="d-1" canOperate={canOperate} />);
}

async function openWifi(ssid: string) {
  const row = screen.getByText(ssid).closest("tr")!;
  await userEvent.click(within(row).getByRole("button", { name: "Ubah" }));
  return screen.findByRole("dialog");
}

describe("AcsSummaryTab changes", () => {
  beforeEach(() => {
    m.wifi.mockReset();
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
});

function wanCard(name: string) {
  return within(
    screen.getByText(name).closest(".ant-descriptions")! as HTMLElement,
  );
}

async function openAdd() {
  renderTab(true);
  await userEvent.click(screen.getByRole("button", { name: "Tambah koneksi" }));
  return within(await screen.findByRole("dialog"));
}

async function save(dialog: ReturnType<typeof within>) {
  await userEvent.click(dialog.getByRole("button", { name: "Simpan" }));
}

describe("AcsSummaryTab WAN connections", () => {
  beforeEach(() => {
    m.add.mockReset();
    m.update.mockReset();
    m.remove.mockReset();
  });

  it("offers a viewer no way to add, change or delete a connection", () => {
    renderTab(false);
    for (const name of ["Tambah koneksi", "Ubah", "Hapus"]) {
      expect(screen.queryByRole("button", { name })).not.toBeInTheDocument();
    }
  });

  it("offers no change or delete on the TR069 connection", () => {
    renderTab(true);
    const card = wanCard(tr069.name);
    expect(card.queryByRole("button", { name: "Ubah" })).toBeNull();
    expect(card.queryByRole("button", { name: "Hapus" })).toBeNull();
    expect(
      wanCard("PPP").getByRole("button", { name: "Ubah" }),
    ).toBeInTheDocument();
  });

  it("shows mode, service, NAT and bind of each connection", () => {
    renderTab(true);
    const card = wanCard("PPP");
    expect(card.getByText("Route")).toBeInTheDocument();
    expect(card.getByText("LAN1")).toBeInTheDocument();
    expect(card.getByText("Ya")).toBeInTheDocument();
  });

  it("adds a PPPoE route connection with the exact spec", async () => {
    const dialog = await openAdd();
    await userEvent.type(dialog.getByLabelText("Nama koneksi"), "INTERNET-2");
    const vlan = dialog.getByLabelText("VLAN");
    await userEvent.clear(vlan);
    await userEvent.type(vlan, "300");
    await userEvent.type(dialog.getByLabelText("User PPPoE"), "pel-2");
    await userEvent.type(dialog.getByLabelText("Password PPPoE"), "rahasia");
    await userEvent.click(dialog.getByRole("checkbox", { name: "LAN1" }));
    await save(dialog);
    await waitFor(() =>
      expect(m.add).toHaveBeenCalledWith(
        {
          type: "pppoe",
          mode: "route",
          name: "INTERNET-2",
          enabled: true,
          vlanId: 300,
          priority: 0,
          service: "INTERNET",
          nat: true,
          username: "pel-2",
          password: "rahasia",
          addressing: "",
          ip: "",
          mask: "",
          gateway: "",
          dns: [],
          mtu: 0,
          bind: ["LAN1"],
        },
        expect.anything(),
      ),
    );
  });

  it("offers the SSIDs as bind targets by name", async () => {
    const dialog = await openAdd();
    expect(
      dialog.getByRole("checkbox", { name: "Contoh-WiFi (SSID1)" }),
    ).toBeInTheDocument();
    expect(dialog.getByRole("checkbox", { name: "LAN4" })).toBeInTheDocument();
    expect(dialog.queryByRole("checkbox", { name: "LAN5" })).toBeNull();
  });

  it("hides the account and NAT on a bridge", async () => {
    const dialog = await openAdd();
    await userEvent.click(dialog.getByText("Bridge"));
    expect(dialog.queryByLabelText("User PPPoE")).toBeNull();
    expect(dialog.queryByLabelText("Password PPPoE")).toBeNull();
    expect(dialog.queryByLabelText("NAT")).toBeNull();
  });

  it("requires IP, mask and gateway for static IPoE", async () => {
    const dialog = await openAdd();
    await userEvent.click(dialog.getByText("IPoE"));
    await userEvent.click(dialog.getByText("Statis"));
    await userEvent.type(dialog.getByLabelText("Nama koneksi"), "IPTV");
    await save(dialog);
    expect(await dialog.findAllByText("Isi alamat IPv4")).toHaveLength(3);
    expect(m.add).not.toHaveBeenCalled();
  });

  it("refuses the TR-069 VLAN before sending", async () => {
    const dialog = await openAdd();
    await userEvent.type(dialog.getByLabelText("Nama koneksi"), "X");
    const vlan = dialog.getByLabelText("VLAN");
    await userEvent.clear(vlan);
    await userEvent.type(vlan, "1012");
    await save(dialog);
    expect(
      await dialog.findByText("VLAN ini dipakai koneksi TR-069"),
    ).toBeInTheDocument();
    expect(m.add).not.toHaveBeenCalled();
  });

  it("edits with the summary's values and the path, omitting an empty password", async () => {
    renderTab(true);
    await userEvent.click(wanCard("PPP").getByRole("button", { name: "Ubah" }));
    const dialog = within(await screen.findByRole("dialog"));
    expect(dialog.getByLabelText("Nama koneksi")).toHaveValue("PPP");
    expect(dialog.getByLabelText("User PPPoE")).toHaveValue("pelanggan-001");
    expect(dialog.getByLabelText("VLAN")).toHaveValue("217");
    expect(dialog.getByLabelText("IPoE")).toBeDisabled();
    await save(dialog);
    await waitFor(() => expect(m.update).toHaveBeenCalled());
    const spec = m.update.mock.calls[0][0];
    expect(spec).toEqual({
      path: pppPath,
      type: "pppoe",
      mode: "route",
      name: "PPP",
      enabled: true,
      vlanId: 217,
      priority: 0,
      service: "INTERNET",
      nat: true,
      username: "pelanggan-001",
      addressing: "",
      ip: "",
      mask: "",
      gateway: "",
      dns: [],
      mtu: 1492,
      bind: ["LAN1"],
    });
    expect(spec).not.toHaveProperty("password");
  });

  it("starts DNS empty on edit, shows the current one, and sends none when only the name changed", async () => {
    renderTab(true);
    await userEvent.click(wanCard("PPP").getByRole("button", { name: "Ubah" }));
    const dialog = within(await screen.findByRole("dialog"));
    expect(dialog.getByLabelText("DNS")).toHaveValue("");
    expect(
      dialog.getByText("Kosongkan agar DNS tidak diubah"),
    ).toBeInTheDocument();
    expect(dialog.getByText("Sekarang: 8.8.8.8")).toBeInTheDocument();
    const name = dialog.getByLabelText("Nama koneksi");
    await userEvent.clear(name);
    await userEvent.type(name, "PPP-2");
    await save(dialog);
    await waitFor(() => expect(m.update).toHaveBeenCalled());
    expect(m.update.mock.calls[0][0]).toMatchObject({ name: "PPP-2", dns: [] });
  });

  it("requires the PPPoE username on edit", async () => {
    renderTab(true);
    await userEvent.click(wanCard("PPP").getByRole("button", { name: "Ubah" }));
    const dialog = within(await screen.findByRole("dialog"));
    await userEvent.clear(dialog.getByLabelText("User PPPoE"));
    await save(dialog);
    expect(await dialog.findByText("1–64 karakter")).toBeInTheDocument();
    expect(m.update).not.toHaveBeenCalled();
  });

  it("locks the mode of a bridge on edit and keeps sending bridge", async () => {
    const bridge: AcsWan = { ...ppp, name: "BR", mode: "bridge", nat: false };
    renderTab(true, { ...summary, wan: [tr069, bridge] });
    await userEvent.click(wanCard("BR").getByRole("button", { name: "Ubah" }));
    const dialog = within(await screen.findByRole("dialog"));
    expect(dialog.getByLabelText("Route")).toBeDisabled();
    expect(dialog.getByLabelText("Bridge")).toBeDisabled();
    await save(dialog);
    await waitFor(() => expect(m.update).toHaveBeenCalled());
    expect(m.update.mock.calls[0][0]).toMatchObject({ mode: "bridge" });
  });

  it("refuses TR069 in a custom connection's name", async () => {
    const dialog = await openAdd();
    await userEvent.type(dialog.getByLabelText("Nama koneksi"), "my_tr069");
    await save(dialog);
    expect(
      await dialog.findByText("Nama tidak boleh memuat TR069"),
    ).toBeInTheDocument();
    expect(m.add).not.toHaveBeenCalled();
  });

  it("refuses the VLAN of every TR-069 connection", async () => {
    const second: AcsWan = {
      ...tr069,
      path: wanBase + "WANIPConnection.3.",
      name: "2_TR069_VID_100",
      vlan: "100",
    };
    renderTab(true, { ...summary, wan: [tr069, second, ppp] });
    await userEvent.click(
      screen.getByRole("button", { name: "Tambah koneksi" }),
    );
    const dialog = within(await screen.findByRole("dialog"));
    await userEvent.type(dialog.getByLabelText("Nama koneksi"), "X");
    const vlan = dialog.getByLabelText("VLAN");
    await userEvent.clear(vlan);
    await userEvent.type(vlan, "100");
    await save(dialog);
    expect(
      await dialog.findByText("VLAN ini dipakai koneksi TR-069"),
    ).toBeInTheDocument();
    expect(m.add).not.toHaveBeenCalled();
  });

  it("deletes a connection only after confirmation", async () => {
    renderTab(true);
    await userEvent.click(
      wanCard("PPP").getByRole("button", { name: "Hapus" }),
    );
    expect(
      await screen.findByText(
        "Hapus koneksi PPP? Layanan di koneksi ini akan putus",
      ),
    ).toBeInTheDocument();
    expect(m.remove).not.toHaveBeenCalled();
    await userEvent.click(screen.getByRole("button", { name: "Ya, hapus" }));
    expect(m.remove).toHaveBeenCalledWith(pppPath, expect.anything());
  });
});
