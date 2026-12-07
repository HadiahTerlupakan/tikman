import { Badge, Button, Dropdown, Empty, Typography } from "antd";
import { CloseOutlined, PhoneOutlined } from "@ant-design/icons";
import { useCallStore, type MissedCall } from "@/application/stores/callStore";
import { colors } from "@/shared/theme/colors";
import { shortTime } from "./conversationSummary";

const { Text } = Typography;

interface CallBellProps {
  /** Opens one thread in the inbox. */
  onOpen: (conversationId: string) => void;
  /** Opens the Panggilan tab. */
  onSeeAll: () => void;
}

function caller(call: MissedCall): string {
  if (call.name) return call.name;
  return call.phone ? `+${call.phone}` : "Nomor tidak dikenal";
}

/**
 * The navbar phone beside the bell: green while a customer is calling, and a
 * count of the calls nobody answered until a CS clears them.
 */
export function CallBell({ onOpen, onSeeAll }: CallBellProps) {
  const missed = useCallStore((s) => s.missed);
  const ringing = useCallStore(
    (s) => !!s.call && !s.call.mine && !s.call.agent,
  );
  const onCall = useCallStore((s) => !!s.call?.mine);
  const dismiss = useCallStore((s) => s.dismissMissed);
  const clearAll = useCallStore((s) => s.clearMissed);

  const panel = (
    <div
      style={{
        width: 320,
        background: colors.surface,
        border: `1px solid ${colors.border}`,
        borderRadius: 10,
        overflow: "hidden",
      }}
    >
      <div
        style={{
          padding: "10px 14px",
          borderBottom: `1px solid ${colors.border}`,
          fontSize: 13,
          fontWeight: 500,
          display: "flex",
          justifyContent: "space-between",
          alignItems: "center",
        }}
      >
        Panggilan tak terjawab ({missed.length})
        {missed.length > 0 && (
          <Button type="link" size="small" onClick={clearAll}>
            Hapus semua
          </Button>
        )}
      </div>

      {missed.length === 0 ? (
        <div style={{ padding: "18px 14px" }}>
          <Empty
            image={Empty.PRESENTED_IMAGE_SIMPLE}
            description="Tidak ada panggilan tak terjawab"
          />
        </div>
      ) : (
        <div style={{ maxHeight: 360, overflowY: "auto" }}>
          {missed.map((call) => (
            <div
              key={call.callId}
              style={{
                display: "flex",
                gap: 10,
                alignItems: "center",
                padding: "10px 14px",
                borderBottom: `1px solid ${colors.border}`,
              }}
            >
              <PhoneOutlined style={{ color: colors.danger }} />
              <div style={{ minWidth: 0, flex: 1 }}>
                <Text ellipsis style={{ fontSize: 13, fontWeight: 500 }}>
                  {caller(call)}
                </Text>
                <div style={{ display: "flex", gap: 8, alignItems: "center" }}>
                  <Text type="secondary" style={{ fontSize: 11 }}>
                    {shortTime(new Date(call.at).toISOString())}
                  </Text>
                  {call.conversationId && (
                    <Button
                      type="link"
                      size="small"
                      style={{ padding: 0, height: "auto", fontSize: 12 }}
                      onClick={() => onOpen(call.conversationId as string)}
                    >
                      Buka chat
                    </Button>
                  )}
                </div>
              </div>
              <Button
                type="text"
                size="small"
                aria-label="Hapus dari daftar"
                icon={<CloseOutlined />}
                onClick={() => dismiss(call.callId)}
              />
            </div>
          ))}
        </div>
      )}

      <Button
        type="link"
        block
        onClick={onSeeAll}
        style={{ height: 40, color: colors.success }}
      >
        Lihat riwayat panggilan
      </Button>
    </div>
  );

  const color = ringing || onCall ? colors.success : "#a1a1aa";

  return (
    <Dropdown
      dropdownRender={() => panel}
      trigger={["click"]}
      placement="bottomRight"
    >
      <span
        role="button"
        aria-label="Panggilan WhatsApp"
        style={{
          display: "inline-flex",
          alignItems: "center",
          cursor: "pointer",
          padding: 4,
        }}
      >
        {/* title="" for the reason NotificationBell gives: Ant Design's native
            title tooltip would sit beside the panel. */}
        <Badge
          count={missed.length}
          dot={ringing && missed.length === 0}
          title=""
        >
          <PhoneOutlined
            className={ringing ? "call-bell-ringing" : undefined}
            style={{ fontSize: 18, color, display: "block" }}
          />
        </Badge>
      </span>
    </Dropdown>
  );
}
