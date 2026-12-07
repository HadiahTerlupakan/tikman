// Map node and edge ids are free-form text, typed in or copied from an
// imported KMZ, so each must reach the API as exactly one path segment: left
// raw, an id of "../../cs/messages" turns an admin's Delete on the map into
// DELETE /api/v1/cs/messages. Browsers resolve "." and ".." segments even when
// percent-encoded, so those two cannot be made safe by encoding and are refused.
function pathSegment(value: string): string {
  if (value === "." || value === "..") {
    throw new Error(`"${value}" cannot be addressed as a path segment`);
  }
  return encodeURIComponent(value);
}

export const API_ENDPOINTS = {
  // Auth
  AUTH_LOGIN: "/api/v1/auth/login",
  AUTH_LOGOUT: "/api/v1/auth/logout",
  AUTH_ME: "/api/v1/auth/me",
  AUTH_FIREBASE_TOKEN: "/api/v1/auth/firebase-token",

  // Users
  USERS: "/api/v1/users",
  USER_BY_ID: (id: string) => `/api/v1/users/${id}`,

  // Sites
  SITES: "/api/v1/sites",
  SITE_BY_ID: (id: string) => `/api/v1/sites/${id}`,

  // Settings
  SETTINGS: "/api/v1/settings",
  SETTINGS_BROWSER: "/api/v1/settings/browser",
  SETTING_BY_NAME: (name: string) => `/api/v1/settings/${name}`,

  // OLTs
  OLTS: "/api/v1/olts",
  OLT_BY_ID: (id: string) => `/api/v1/olts/${id}`,
  OLT_STATS: (id: string) => `/api/v1/olts/${id}/stats`,
  OLT_UNCONFIGURED_ONUS: (id: string) => `/api/v1/olts/${id}/unconfigured-onus`,
  OLT_VLANS: (id: string) => `/api/v1/olts/${id}/vlans`,
  OLT_TCONT_PROFILES: (id: string) => `/api/v1/olts/${id}/tcont-profiles`,
  OLT_VLAN_PROFILES: (id: string) => `/api/v1/olts/${id}/vlan-profiles`,
  OLT_ONU_TYPES: (id: string) => `/api/v1/olts/${id}/onu-types`,
  OLT_DISCOVER_NOW: (id: string) => `/api/v1/olts/${id}/discover-now`,
  OLT_PON_HEALTH: (id: string) => `/api/v1/olts/${id}/pon-health`,
  ONTS_TROUBLED: "/api/v1/onts/troubled",
  OLT_SYSTEM: (id: string) => `/api/v1/olts/${id}/system`,
  OLT_TRAFFIC: (id: string) => `/api/v1/olts/${id}/metrics/traffic`,
  // The id is the configuration page's decoded :id route param, so a link
  // carrying %2F or %3F would otherwise steer this POST to another endpoint.
  OLT_SYSTEM_REFRESH: (id: string) =>
    `/api/v1/olts/${encodeURIComponent(id)}/system/refresh`,
  TEST_OLT_CONNECTION: "/api/v1/olts/test-connection",

  // ONTs
  ONTS: "/api/v1/onts",
  DASHBOARD_STATS: "/api/v1/dashboard/stats",
  ONT_BY_ID: (id: string) => `/api/v1/onts/${id}`,
  ONT_LATEST_METRICS: (id: string) => `/api/v1/onts/${id}/metrics`,
  ONT_METRICS_HISTORY: (id: string) => `/api/v1/onts/${id}/metrics/history`,
  ONT_REALTIME_METRICS: (id: string) => `/api/v1/onts/${id}/metrics/realtime`,
  ONT_TIMESERIES: (id: string) => `/api/v1/onts/${id}/metrics/timeseries`,
  ONT_REMOVAL_PREVIEW: (id: string) => `/api/v1/onts/${id}/removal/preview`,
  ONT_EVENTS: (id: string) => `/api/v1/onts/${id}/events`,
  ONT_SERVICE_CONFIG: (id: string) => `/api/v1/onts/${id}/service-config`,
  ONT_AVAILABILITY: (id: string) => `/api/v1/onts/${id}/availability`,

  // Provisioning
  ONT_PROVISION: (id: string) => `/api/v1/onts/${id}/provision`,
  ONT_PROVISION_JOBS: (id: string) => `/api/v1/onts/${id}/provision-jobs`,
  PROVISION_JOB_BY_ID: (id: string) => `/api/v1/provision-jobs/${id}`,
  ZTE_GPON_REGISTER: (id: string) => `/api/v1/olts/${id}/gpon/register`,
  ZTE_GPON_CONFIGURE: (id: string) => `/api/v1/onts/${id}/gpon/configure`,
  ZTE_GPON_PREVIEW_REGISTER: (id: string) => `/api/v1/olts/${id}/gpon/preview`,
  ZTE_GPON_PREVIEW_CONFIGURE: (id: string) => `/api/v1/onts/${id}/gpon/preview`,

  // Config Templates
  CONFIG_TEMPLATES: "/api/v1/config-templates",
  CONFIG_TEMPLATE_BY_ID: (id: string) => `/api/v1/config-templates/${id}`,

  // WireGuard VPN
  WIREGUARD_SERVER: "/api/v1/wireguard/server",
  WIREGUARD_PEERS: "/api/v1/wireguard/peers",
  WIREGUARD_PEER_BY_ID: (id: string) => `/api/v1/wireguard/peers/${id}`,
  WIREGUARD_PEER_CONFIG: (id: string, format: string) =>
    `/api/v1/wireguard/peers/${id}/config?format=${format}`,
  WIREGUARD_PEER_TEST: (id: string) => `/api/v1/wireguard/peers/${id}/test`,
  WIREGUARD_SUGGESTED_SUBNETS: (siteId: string) =>
    `/api/v1/wireguard/sites/${siteId}/suggested-subnets`,

  // CPEs managed by acsd (TR-069)
  ACS_DEVICES: "/api/v1/acs/devices",
  ACS_DEVICE_BY_ID: (id: string) => `/api/v1/acs/devices/${id}`,
  ACS_DEVICE_PARAMETERS: (id: string) => `/api/v1/acs/devices/${id}/parameters`,
  ACS_DEVICE_WIFI: (id: string, index: number) =>
    `/api/v1/acs/devices/${id}/wifi/${index}`,
  ACS_DEVICE_WAN: (id: string) => `/api/v1/acs/devices/${id}/wan`,
  ACS_DEVICE_ACTION: (id: string, action: string) =>
    `/api/v1/acs/devices/${id}/${action}`,

  // MikroTik border routers
  MIKROTIK_ROUTERS: "/api/v1/routers",
  MIKROTIK_ROUTER_BY_ID: (id: string) => `/api/v1/routers/${id}`,
  MIKROTIK_ROUTER_TEST: "/api/v1/routers/test-connection",
  MIKROTIK_ROUTER_REFRESH: (id: string) => `/api/v1/routers/${id}/refresh`,
  MIKROTIK_ROUTER_TRUST: (id: string) =>
    `/api/v1/routers/${id}/trust-certificate`,
  MIKROTIK_ROUTER_INTERFACES: (id: string) =>
    `/api/v1/routers/${id}/interfaces`,
  MIKROTIK_ROUTER_TRAFFIC: (id: string, interfaceId: string) =>
    `/api/v1/routers/${id}/interfaces/${interfaceId}/traffic`,
  MIKROTIK_ROUTER_SESSIONS: (id: string) =>
    `/api/v1/routers/${id}/bgp/sessions`,
  MIKROTIK_ROUTER_EVENTS: (id: string) => `/api/v1/routers/${id}/bgp/events`,
  MIKROTIK_ROUTER_BRAS: (id: string) => `/api/v1/routers/${id}/bras`,
  MIKROTIK_ROUTER_FLOWS: (id: string, read: string) =>
    `/api/v1/routers/${id}/flows/${read}`,
  MIKROTIK_ROUTER_BGP: (id: string, read: string) =>
    `/api/v1/routers/${id}/bgp/${read}`,

  // Managed switches
  SWITCHES: "/api/v1/switches",
  SWITCH_BY_ID: (id: string) => `/api/v1/switches/${id}`,
  SWITCH_TEST: "/api/v1/switches/test-connection",
  SWITCH_INTERFACES: (id: string) => `/api/v1/switches/${id}/interfaces`,
  SWITCH_VLANS: (id: string) => `/api/v1/switches/${id}/vlans`,
  SWITCH_NEIGHBORS: (id: string) => `/api/v1/switches/${id}/neighbors`,
  SWITCH_BACKUPS: (id: string) => `/api/v1/switches/${id}/backups`,
  SWITCH_BACKUP: (id: string, backupId: string) =>
    `/api/v1/switches/${id}/backups/${backupId}`,
  SWITCH_BACKUP_DIFF: (id: string) => `/api/v1/switches/${id}/backups/diff`,
  SWITCH_BACKUP_NOW: (id: string) => `/api/v1/switches/${id}/backup`,
  SWITCH_TRUST_HOST_KEY: (id: string) =>
    `/api/v1/switches/${id}/trust-host-key`,

  // Fibre plant: where a subscriber's drop lands. The cabinet/feed/route
  // endpoints that used to live here (ODCS, ODPS, ODC_FEED_LIST,
  // ODC_FEED_ROUTE, ODP_ROUTE) were removed along with their last frontend
  // callers: the backend routes themselves were already gone (deleted with
  // the rest of the fixed ODC/ODP package), so those constants pointed at
  // 404s with nothing to say so.
  // ODP_SUBSCRIBERS is gone: subscribersOn() now reads ONTS filtered by
  // odp_id, since /odps/:id/subscribers was deleted with the rest of the
  // distribution package.
  ONT_ODP: (id: string) => `/api/v1/onts/${id}/odp`,

  // Push notifications
  PUSH_SUBSCRIBE: "/api/v1/push/subscribe",

  // CS inbox
  CS_STREAM: "/api/v1/cs/stream",
  CS_CALLS: "/api/v1/cs/calls",
  CS_CALL_ACTION: (id: string, action: "answer" | "reject" | "hangup") =>
    `/api/v1/cs/calls/${pathSegment(id)}/${action}`,
  CS_CALL_AUDIO: (id: string) => `/api/v1/cs/calls/${pathSegment(id)}/audio`,
  CS_LINK_PREVIEW: "/api/v1/cs/link-preview",
  CS_CONVERSATIONS: "/api/v1/cs/conversations",
  CS_MESSAGES: (id: string) => `/api/v1/cs/conversations/${id}/messages`,
  CS_MEDIA_UPLOAD: (id: string) => `/api/v1/cs/conversations/${id}/media`,
  CS_TYPING: (id: string) => `/api/v1/cs/conversations/${id}/typing`,
  CS_ASSIGN: (id: string) => `/api/v1/cs/conversations/${id}/assign`,
  CS_STATUS: (id: string) => `/api/v1/cs/conversations/${id}/status`,
  CS_LINK_ONT: (id: string) => `/api/v1/cs/conversations/${id}/ont`,
  CS_MEDIA: (messageId: string) => `/api/v1/cs/media/${messageId}`,
  CS_AVATAR: (id: string) => `/api/v1/cs/conversations/${id}/avatar`,
  CS_QUICK_REPLIES: "/api/v1/cs/quick-replies",
  CS_QUICK_REPLY_BY_ID: (id: string) => `/api/v1/cs/quick-replies/${id}`,
  CS_WA_ACCOUNTS: "/api/v1/cs/wa-accounts",
  CS_WA_CONNECT: (id: string) => `/api/v1/cs/wa-accounts/${id}/connect`,
  CS_WA_DISCONNECT: (id: string) => `/api/v1/cs/wa-accounts/${id}/disconnect`,
  CS_WA_ACCOUNT_BY_ID: (id: string) => `/api/v1/cs/wa-accounts/${id}`,
  CS_WA_ACCOUNT_MESSAGES: (id: string) =>
    `/api/v1/cs/wa-accounts/${id}/messages`,
  CS_MESSAGE_BY_ID: (id: string) => `/api/v1/cs/messages/${id}`,
  CS_ALL_MESSAGES: "/api/v1/cs/messages",
  CS_WA_CHANNELS: "/api/v1/cs/wa-channels",
  CS_WA_CHANNELS_REFRESH: "/api/v1/cs/wa-channels/refresh",
  CS_BROADCASTS: "/api/v1/cs/broadcasts",
  CS_BROADCASTS_MEDIA: "/api/v1/cs/broadcasts/media",
  CS_PERFORMANCE_SUMMARY: "/api/v1/cs/performance/summary",
  CS_PERFORMANCE_WAITS: "/api/v1/cs/performance/waits",
  CS_GROUPS: "/api/v1/cs/groups",
  CS_GROUP: (id: string) => `/api/v1/cs/groups/${id}`,
  CS_GROUP_MESSAGES: (id: string) => `/api/v1/cs/groups/${id}/messages`,
  CS_GROUP_MEDIA_UPLOAD: (id: string) => `/api/v1/cs/groups/${id}/media`,
  CS_GROUP_MEDIA: (messageId: string) => `/api/v1/cs/group-media/${messageId}`,
  CS_GROUPS_REFRESH: "/api/v1/cs/groups/refresh",
  CS_GROUP_ACTIONS: (id: string) => `/api/v1/cs/groups/${id}/actions`,
  CS_GROUP_ACTION: (id: string) => `/api/v1/cs/group-actions/${id}`,
  CS_GROUP_AVATAR: (id: string) => `/api/v1/cs/groups/${id}/avatar`,
  CS_GROUP_MEMBER_AVATAR: (id: string, jid: string) =>
    `/api/v1/cs/groups/${id}/member-avatar?jid=${encodeURIComponent(jid)}`,
  CS_GROUP_PIN: (id: string) => `/api/v1/cs/groups/${id}/pin`,
  CS_GROUP_TYPING: (id: string) => `/api/v1/cs/groups/${id}/typing`,
  CS_GROUP_HISTORY_REQUEST: (id: string) => `/api/v1/cs/groups/${id}/history`,
  CS_GROUP_STARRED: (id: string) => `/api/v1/cs/groups/${id}/starred`,
  CS_GROUP_POLLS: (id: string) => `/api/v1/cs/groups/${id}/polls`,
  CS_GROUP_MESSAGE: (id: string, messageId: string) =>
    `/api/v1/cs/groups/${id}/messages/${messageId}`,

  // Network map: free-form nodes and the fiber runs between them
  MAPPING_NODES: "/api/v1/mapping/nodes",
  MAPPING_NODE: (nodeId: string) =>
    `/api/v1/mapping/nodes/${pathSegment(nodeId)}`,
  MAPPING_EDGES: "/api/v1/mapping/edges",
  MAPPING_EDGE: (edgeId: string) =>
    `/api/v1/mapping/edges/${pathSegment(edgeId)}`,
  MAPPING_EXPORT: "/api/v1/mapping/export",
  MAPPING_IMPORT_PREVIEW: "/api/v1/mapping/import/preview",
  MAPPING_IMPORT_COMMIT: "/api/v1/mapping/import/commit",

  // Daily LibreNMS graph reports sent to WhatsApp and Telegram groups
  GRAPH_REPORTS: "/api/v1/graph-reports",
  GRAPH_REPORT: (id: string) => `/api/v1/graph-reports/${id}`,
  GRAPH_REPORT_SEND: (id: string) => `/api/v1/graph-reports/${id}/send`,
  GRAPH_REPORT_PREVIEW: "/api/v1/graph-reports/preview",
  PORT_ALERT_DESTINATION: "/api/v1/graph-reports/port-alert-destination",
  TELEGRAM_CHATS: "/api/v1/graph-reports/telegram/chats",
  LIBRENMS_DEVICES: "/api/v1/graph-reports/librenms/devices",
  LIBRENMS_DEVICE_PORTS: (deviceId: number) =>
    `/api/v1/graph-reports/librenms/devices/${deviceId}/ports`,
  LIBRENMS_GRAPH: "/api/v1/graph-reports/librenms/graph",
} as const;
