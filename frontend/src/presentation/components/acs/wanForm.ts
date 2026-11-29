import type { Rule } from "antd/es/form";
import type {
  AcsWan,
  AcsWanMode,
  AcsWanSpec,
  AcsWanType,
} from "@/domain/entities";

export interface WanValues {
  type: AcsWanType;
  mode: AcsWanMode;
  name: string;
  enabled: boolean;
  vlanId: number | null;
  priority: number | null;
  service: string;
  nat: boolean;
  username?: string;
  password?: string;
  addressing: string;
  ip?: string;
  mask?: string;
  gateway?: string;
  // Comma separated in the form, a list in the spec.
  dns?: string;
  mtu: number | null;
  bind: string[];
}

export const SERVICES = ["INTERNET", "VoIP", "OTHER"];
const MAX_DNS = 2;
const MTU_MIN = 576;
const MTU_MAX = 1500;
const IPV4 =
  /^((25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\.){3}(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)$/;

export const NEW_WAN: WanValues = {
  type: "pppoe",
  mode: "route",
  name: "",
  enabled: true,
  vlanId: 0,
  priority: 0,
  service: "INTERNET",
  nat: true,
  addressing: "dhcp",
  mtu: 0,
  bind: [],
};

// Bridge always lives in a WANPPPConnection, so a PPP object reads as PPPoE.
export function valuesFrom(w: AcsWan): WanValues {
  return {
    type: w.kind === "ppp" ? "pppoe" : "ipoe",
    mode: w.mode,
    name: w.name,
    enabled: w.enabled,
    vlanId: w.vlanEnabled ? Number(w.vlan) || 0 : 0,
    priority: w.priority,
    service: w.service,
    nat: w.nat,
    username: w.username,
    addressing: w.addressing.toLowerCase() || "dhcp",
    ip: w.ip,
    mask: w.mask,
    gateway: w.gateway,
    // Empty means "leave DNS as it is"; the current list is shown beside it.
    dns: "",
    mtu: w.mtu,
    bind: w.bind,
  };
}

function splitDns(dns?: string): string[] {
  return (dns ?? "")
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
}

// Leaves that do not apply to the chosen type/mode go out empty, so the
// server never writes a stale account or address left in a hidden field.
export function specFrom(v: WanValues, path?: string): AcsWanSpec {
  const route = v.mode === "route";
  const pppoe = route && v.type === "pppoe";
  const ipoe = route && v.type === "ipoe";
  const fixed = ipoe && v.addressing === "static";
  const spec: AcsWanSpec = {
    type: v.type,
    mode: v.mode,
    name: v.name,
    enabled: v.enabled,
    vlanId: v.vlanId ?? 0,
    priority: v.priority ?? 0,
    service: v.service,
    nat: route && v.nat,
    username: pppoe ? v.username ?? "" : "",
    addressing: ipoe ? v.addressing : "",
    ip: fixed ? v.ip ?? "" : "",
    mask: fixed ? v.mask ?? "" : "",
    gateway: fixed ? v.gateway ?? "" : "",
    dns: route ? splitDns(v.dns) : [],
    mtu: v.mtu ?? 0,
    bind: v.bind,
  };
  if (path) spec.path = path;
  if (pppoe && v.password) spec.password = v.password;
  return spec;
}

export const ipv4Rules: Rule[] = [
  { required: true, pattern: IPV4, message: "Isi alamat IPv4" },
];

export const dnsRule: Rule = {
  validator: async (_, value?: string) => {
    const list = splitDns(value);
    if (list.length > MAX_DNS || list.some((d) => !IPV4.test(d)))
      throw new Error("Paling banyak 2 alamat IPv4, pisahkan dengan koma");
  },
};

// The summary flags a connection named TR069 as acsd's own and hides its
// edit and delete, so a custom one may not take that name.
export const nameRule: Rule = {
  validator: async (_, value?: string) => {
    if (/tr069/i.test(value ?? ""))
      throw new Error("Nama tidak boleh memuat TR069");
  },
};

export const mtuRule: Rule = {
  validator: async (_, value?: number | null) => {
    if (value && (value < MTU_MIN || value > MTU_MAX))
      throw new Error("0 atau 576–1500");
  },
};

// Sharing the TR-069 VLAN would cut acsd off from the ONT.
// The F670 carries two (VLAN 100 and 1012), so every one is checked.
export function vlanRule(tr069Vlans: string[]): Rule {
  return {
    validator: async (_, value?: number | null) => {
      if (value && tr069Vlans.includes(String(value)))
        throw new Error("VLAN ini dipakai koneksi TR-069");
    },
  };
}
