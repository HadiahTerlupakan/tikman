// Mirrors the api's ACS device JSON (camelCased by humps).

export type AcsDeviceState = "quarantined" | "active" | "disabled";

export type AcsAction = "summon" | "refresh" | "reboot";

export interface AcsDeviceRow {
  id: string;
  serialNumber: string;
  manufacturer: string;
  productClass: string;
  softwareVersion: string;
  state: AcsDeviceState;
  remoteIp: string;
  lastInformAt?: string;
  ontId: string | null;
  online: boolean;
  pppoeUsername: string;
  rxDbm?: number;
}

export type AcsWanType = "pppoe" | "ipoe";
export type AcsWanMode = "route" | "bridge";

export interface AcsWan {
  path: string;
  name: string;
  kind: "ppp" | "ip";
  status: string;
  ip: string;
  username: string;
  vlan: string;
  uptimeSeconds?: number;
  enabled: boolean;
  mode: AcsWanMode;
  service: string;
  nat: boolean;
  priority: number;
  vlanEnabled: boolean;
  // Labels the form offers: "LAN1".., "SSID1"..
  bind: string[];
  addressing: string;
  mask: string;
  gateway: string;
  dns: string[];
  mtu: number;
  // The management connection: never edited, deleted or shared a VLAN with.
  tr069: boolean;
}

export interface AcsWifi {
  index: number;
  path: string;
  ssid: string;
  // TR-098 BeaconType: "Basic" is an open (or WEP) SSID.
  security: string;
  band: string;
  status: string;
  channel: string;
  enabled: boolean;
  clients: number;
}

export interface AcsHost {
  hostName: string;
  ip: string;
  interface: string;
  active: boolean;
}

export interface AcsOptical {
  rxDbm?: number;
  txDbm?: number;
  temperatureC?: number;
  voltageV?: number;
}

export interface AcsSummary {
  uptimeSeconds?: number;
  wan: AcsWan[];
  wifi: AcsWifi[];
  hosts: AcsHost[];
  optical?: AcsOptical;
  lanPorts: number;
}

export interface AcsTask {
  id: string;
  kind: string;
  status: "queued" | "sent" | "done" | "failed" | "expired";
  attempts: number;
  faultCode?: string;
  faultString?: string;
  createdAt: string;
  doneAt?: string;
}

export interface AcsEvent {
  id: string;
  events: string[];
  remoteIp: string;
  at: string;
}

export interface AcsDeviceDetail extends AcsDeviceRow {
  dataModel: string;
  lastBootAt?: string;
  crUrl: string;
  summary: AcsSummary;
  tasks: AcsTask[];
  events: AcsEvent[];
}

export interface AcsParameter {
  path: string;
  value: string;
  type: string;
  writable?: boolean;
  secret: boolean;
  updatedAt: string;
}

export interface AcsActionResult {
  task?: AcsTask;
  woken: boolean;
}

export interface AcsWifiChange {
  ssid?: string;
  password?: string;
  enabled?: boolean;
}

// Mirrors the api's ACSWanSpec; path is set only on an edit.
export interface AcsWanSpec {
  path?: string;
  type: AcsWanType;
  mode: AcsWanMode;
  name: string;
  enabled: boolean;
  vlanId: number;
  priority: number;
  service: string;
  nat: boolean;
  username: string;
  // Omitted on an edit when unchanged.
  password?: string;
  addressing: string;
  ip: string;
  mask: string;
  gateway: string;
  dns: string[];
  mtu: number;
  bind: string[];
}
