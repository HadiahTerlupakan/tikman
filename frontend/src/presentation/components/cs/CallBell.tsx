import { Badge, Button, Dropdown, Empty } from "antd";
import { PhoneOutlined } from "@ant-design/icons";
import { useCsCalls } from "@/application/hooks/useCsCalls";
import { useCallStore } from "@/application/stores/callStore";
import { colors } from "@/shared/theme/colors";
import { CallHistoryList } from "./CallHistoryList";
import { openMissedCalls } from "./callSummary";

/** How many calls the panel lists before deferring to the Panggilan tab. */
const MAX_LISTED = 6;

interface CallBellProps {
  /** Opens one thread in the inbox. */
  onOpen: (conversationId: string) => void;
  /** Opens the Panggilan tab. */
  onSeeAll: () => void;
}

/**
 * The navbar phone beside the bell: green while a customer is calling, a count
 * of the missed calls nobody has returned yet, and the latest calls.
 */
export function CallBell({ onOpen, onSeeAll }: CallBellProps) {
  const history = useCsCalls("");
  const calls = history.data?.calls ?? [];
  const missed = openMissedCalls(calls);
  const ringing = useCallStore(
    (s) => !!s.call && !s.call.mine && !s.call.agent,
  );
  const onCall = useCallStore((s) => !!s.call?.mine);

  const panel = (
    <div
      style={{
        width: 360,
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
        }}
      >
        Panggilan terbaru
        {missed.length > 0 && (
          <span style={{ color: colors.danger }}>
            {" "}
            · {missed.length} tak terjawab
          </span>
        )}
      </div>

      {calls.length === 0 ? (
        <div style={{ padding: "18px 14px" }}>
          <Empty
            image={Empty.PRESENTED_IMAGE_SIMPLE}
            description="Belum ada panggilan"
          />
        </div>
      ) : (
        <div style={{ maxHeight: 360, overflowY: "auto" }}>
          <CallHistoryList
            calls={calls.slice(0, MAX_LISTED)}
            onSelect={(call) =>
              call.conversationId ? onOpen(call.conversationId) : onSeeAll()
            }
          />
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
