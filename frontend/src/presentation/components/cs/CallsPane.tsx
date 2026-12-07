import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { Alert, App, Button, Input, Select, Space, Typography } from "antd";
import {
  MessageOutlined,
  PhoneOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import { isAxiosError } from "axios";
import type { CsCallRecord, WaAccount } from "@/domain/entities";
import { useCsCalls } from "@/application/hooks/useCsCalls";
import { useCallStore } from "@/application/stores/callStore";
import { CsCallRepository } from "@/infrastructure/repositories/CsCallRepository";
import { colors } from "@/shared/theme/colors";
import { CallHistoryList } from "./CallHistoryList";
import { callSummary, callerName, isMissed } from "./callSummary";
import { shortTime } from "./conversationSummary";

const repository = new CsCallRepository();

const panel = {
  background: colors.surface,
  border: `1px solid ${colors.border}`,
  borderRadius: 10,
  overflow: "hidden",
} as const;

interface CallsPaneProps {
  accounts: WaAccount[];
}

/**
 * The Panggilan tab: every WhatsApp call on the CS numbers, in and out, and a
 * way to call a customer back from here. The call itself plays in the
 * CallDock, on whatever page the CS goes to next.
 */
export function CallsPane({ accounts }: CallsPaneProps) {
  const { message } = App.useApp();
  const [typed, setTyped] = useState("");
  const [search, setSearch] = useState("");
  const [selected, setSelected] = useState<CsCallRecord>();
  const [number, setNumber] = useState("");
  const [from, setFrom] = useState<string>();
  const [dialing, setDialing] = useState(false);
  const onCall = useCallStore((s) => !!s.call);
  const dial = useCallStore((s) => s.dial);
  const history = useCsCalls(search);

  useEffect(() => {
    const timer = setTimeout(() => setSearch(typed.trim()), 300);
    return () => clearTimeout(timer);
  }, [typed]);

  // Only the numbers whose calls TikMan handles (WA_CALL_ACCOUNTS) can dial.
  const callable = useMemo(() => {
    const labels = (history.data?.callAccounts ?? []).map((l) =>
      l.toLowerCase(),
    );
    return accounts.filter(
      (a) => a.status === "connected" && labels.includes(a.label.toLowerCase()),
    );
  }, [accounts, history.data]);
  const fromId =
    from && callable.some((a) => a.id === from) ? from : callable[0]?.id;

  const call = async (phone: string, via?: string, record?: CsCallRecord) => {
    const accountId = via && callable.some((a) => a.id === via) ? via : fromId;
    if (!accountId) return;
    setDialing(true);
    try {
      const placed = await repository.dial(accountId, phone);
      dial({
        callId: placed.callId,
        accountId,
        phone: placed.phone,
        name: record?.customerName,
        conversationId: record?.conversationId,
      });
    } catch (err) {
      message.error(
        isAxiosError(err) && err.response?.status === 400
          ? "Nomor tidak valid"
          : "Gagal menelepon",
      );
    } finally {
      setDialing(false);
    }
  };
  const canCall = callable.length > 0 && !onCall && !dialing;
  const calls = history.data?.calls ?? [];
  const sameNumber = selected
    ? calls.filter((c) => c.phone === selected.phone)
    : [];

  return (
    <div style={{ display: "flex", gap: 12, flex: 1, minHeight: 0 }}>
      <div
        style={{
          ...panel,
          width: 360,
          flexShrink: 0,
          display: "flex",
          flexDirection: "column",
        }}
      >
        <div
          style={{
            padding: "10px 12px",
            borderBottom: `1px solid ${colors.border}`,
          }}
        >
          <Input
            allowClear
            prefix={<SearchOutlined style={{ color: colors.textMuted }} />}
            placeholder="Cari nama atau nomor"
            value={typed}
            onChange={(e) => setTyped(e.target.value)}
            variant="filled"
            style={{ borderRadius: 18 }}
          />
        </div>
        <Typography.Text
          strong
          style={{ padding: "12px 14px 4px", fontSize: 15 }}
        >
          Terbaru
        </Typography.Text>
        <div style={{ flex: 1, overflowY: "auto" }}>
          <CallHistoryList
            calls={calls}
            selectedId={selected?.id}
            onSelect={setSelected}
            onCall={
              canCall ? (c) => call(c.phone, c.waAccountId, c) : undefined
            }
          />
        </div>
      </div>

      <div
        style={{
          ...panel,
          flex: 1,
          minWidth: 0,
          display: "flex",
          flexDirection: "column",
          alignItems: "center",
          justifyContent: "center",
          padding: 24,
          gap: 16,
        }}
      >
        {history.data && callable.length === 0 && (
          <Alert
            type="info"
            showIcon
            message="Telepon belum aktif"
            description="Belum ada nomor WhatsApp yang tersambung dengan telepon aktif (WA_CALL_ACCOUNTS)."
          />
        )}

        {selected ? (
          <Space
            direction="vertical"
            align="center"
            size={12}
            style={{ width: "100%", maxWidth: 420 }}
          >
            <Typography.Title level={4} style={{ margin: 0 }}>
              {callerName(selected)}
            </Typography.Title>
            <Typography.Text type="secondary">
              +{selected.phone}
            </Typography.Text>
            <Space>
              <Button
                type="primary"
                icon={<PhoneOutlined />}
                disabled={!canCall}
                loading={dialing}
                onClick={() =>
                  call(selected.phone, selected.waAccountId, selected)
                }
              >
                Telepon
              </Button>
              {selected.conversationId && (
                <Link to={`/cs?conversation=${selected.conversationId}`}>
                  <Button icon={<MessageOutlined />}>Buka chat</Button>
                </Link>
              )}
              <Button type="text" onClick={() => setSelected(undefined)}>
                Tutup
              </Button>
            </Space>
            <div style={{ width: "100%", marginTop: 8 }}>
              {sameNumber.map((c) => (
                <div
                  key={c.id}
                  style={{
                    display: "flex",
                    justifyContent: "space-between",
                    padding: "8px 0",
                    borderBottom: `1px solid ${colors.border}`,
                    fontSize: 13,
                  }}
                >
                  <Typography.Text type={isMissed(c) ? "danger" : undefined}>
                    {callSummary(c)}
                    {c.agentName ? ` · ${c.agentName}` : ""}
                  </Typography.Text>
                  <Typography.Text type="secondary">
                    {shortTime(c.startedAt)}
                  </Typography.Text>
                </div>
              ))}
            </div>
          </Space>
        ) : (
          <Space
            direction="vertical"
            align="center"
            size={12}
            style={{ width: "100%", maxWidth: 360 }}
          >
            <PhoneOutlined style={{ fontSize: 32, color: colors.success }} />
            <Typography.Text strong>Telepon nomor</Typography.Text>
            <Input
              placeholder="0812 3456 7890"
              value={number}
              onChange={(e) => setNumber(e.target.value)}
              onPressEnter={() => canCall && number.trim() && call(number)}
              inputMode="tel"
              aria-label="Nomor yang ditelepon"
            />
            {callable.length > 1 && (
              <Select
                style={{ width: "100%" }}
                value={fromId}
                onChange={setFrom}
                options={callable.map((a) => ({
                  value: a.id,
                  label: `Dari ${a.label}`,
                }))}
                aria-label="Telepon dari nomor"
              />
            )}
            <Button
              type="primary"
              block
              icon={<PhoneOutlined />}
              disabled={!canCall || !number.trim()}
              loading={dialing}
              onClick={() => call(number)}
            >
              Telepon
            </Button>
          </Space>
        )}
      </div>
    </div>
  );
}
