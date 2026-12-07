import { Button, Empty, Typography } from "antd";
import { PhoneOutlined, UserOutlined } from "@ant-design/icons";
import type { CsCallRecord } from "@/domain/entities";
import { colors } from "@/shared/theme/colors";
import { callSummary, callerName, isMissed } from "./callSummary";
import { shortTime } from "./conversationSummary";

const { Text } = Typography;

interface CallHistoryListProps {
  calls: CsCallRecord[];
  selectedId?: string;
  onSelect: (call: CsCallRecord) => void;
  /** Absent when no number can call out: then there is no call button. */
  onCall?: (call: CsCallRecord) => void;
}

export function CallHistoryList({
  calls,
  selectedId,
  onSelect,
  onCall,
}: CallHistoryListProps) {
  if (calls.length === 0) {
    return (
      <div style={{ padding: "32px 14px" }}>
        <Empty
          image={Empty.PRESENTED_IMAGE_SIMPLE}
          description="Belum ada panggilan"
        />
      </div>
    );
  }

  return (
    <div>
      {calls.map((call) => {
        const missed = isMissed(call);
        const selected = call.id === selectedId;
        return (
          <div
            key={call.id}
            role="button"
            tabIndex={0}
            aria-pressed={selected}
            onClick={() => onSelect(call)}
            onKeyDown={(event) => {
              if (event.key === "Enter" || event.key === " ") {
                event.preventDefault();
                onSelect(call);
              }
            }}
            style={{
              display: "flex",
              gap: 12,
              alignItems: "center",
              padding: "10px 14px",
              cursor: "pointer",
              borderBottom: `1px solid ${colors.border}`,
              background: selected ? "rgba(255,255,255,0.04)" : undefined,
            }}
          >
            <div
              style={{
                width: 36,
                height: 36,
                borderRadius: "50%",
                display: "grid",
                placeItems: "center",
                background: "#27272a",
                color: "#a1a1aa",
                flexShrink: 0,
              }}
            >
              <UserOutlined />
            </div>
            <div style={{ minWidth: 0, flex: 1 }}>
              <Text
                ellipsis
                style={{
                  display: "block",
                  fontSize: 14,
                  fontWeight: 500,
                  color: missed ? colors.danger : undefined,
                }}
              >
                {callerName(call)}
              </Text>
              <Text type="secondary" style={{ fontSize: 12 }}>
                <PhoneOutlined
                  rotate={call.direction === "in" ? 0 : 180}
                  style={{ marginRight: 6 }}
                />
                {callSummary(call)}
                {call.agentName ? ` · ${call.agentName}` : ""}
              </Text>
            </div>
            <Text type="secondary" style={{ fontSize: 12, flexShrink: 0 }}>
              {shortTime(call.startedAt)}
            </Text>
            {onCall && (
              <Button
                type="text"
                size="small"
                aria-label={`Telepon ${callerName(call)}`}
                icon={<PhoneOutlined />}
                onClick={(event) => {
                  event.stopPropagation();
                  onCall(call);
                }}
              />
            )}
          </div>
        );
      })}
    </div>
  );
}
