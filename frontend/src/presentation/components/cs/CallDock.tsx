import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { App, Button, Card, Space, Typography } from "antd";
import {
  AudioMutedOutlined,
  AudioOutlined,
  PhoneOutlined,
  StopOutlined,
} from "@ant-design/icons";
import { isAxiosError } from "axios";
import { useCallStore } from "@/application/stores/callStore";
import { CsCallRepository } from "@/infrastructure/repositories/CsCallRepository";
import {
  startCallAudio,
  type CallAudio,
} from "@/infrastructure/call/callAudio";
import { startRingtone, unlockRingtone } from "@/infrastructure/call/ringtone";

const calls = new CsCallRepository();

function formatDuration(ms: number): string {
  const total = Math.floor(ms / 1000);
  const minutes = Math.floor(total / 60);
  const seconds = String(total % 60).padStart(2, "0");
  return `${minutes}:${seconds}`;
}

/**
 * Rings every CS browser for a customer's WhatsApp call and lets the first to
 * answer talk from here. Fixed to the corner so it shows on whatever page the
 * CS is on.
 */
export function CallDock() {
  const { message } = App.useApp();
  const call = useCallStore((s) => s.call);
  const ended = useCallStore((s) => s.ended);
  const claim = useCallStore((s) => s.claim);
  const clear = useCallStore((s) => s.clear);
  const audio = useRef<CallAudio | null>(null);
  const [busy, setBusy] = useState(false);
  const [muted, setMuted] = useState(false);
  const [now, setNow] = useState(Date.now());

  const ringing = !!call && !call.mine && !call.agent;
  const takenByOther = !!call && !call.mine && !!call.agent;
  const dialing = !!call?.outgoing && !call.answeredAt;

  // A call this CS placed is theirs from the start: open the audio now, so the
  // customer is heard the moment they pick up.
  const dialledId = call?.outgoing ? call.callId : undefined;
  const dialledAccount = call?.accountId;
  useEffect(() => {
    if (!dialledId || !dialledAccount || audio.current) return;
    startCallAudio(dialledId, () => message.warning("Audio panggilan terputus"))
      .then((started) => {
        audio.current = started;
      })
      .catch(() => {
        message.error("Mikrofon tidak bisa dipakai: izinkan akses mikrofon");
        calls.hangup(dialledId, dialledAccount).catch(() => {});
      });
  }, [dialledId, dialledAccount, message]);

  // The wa process ends an unanswered call after 45 s. Past this, its answer
  // was lost (or the number cannot call at all): let go rather than ring
  // forever.
  useEffect(() => {
    if (!dialing || !dialledId || !dialledAccount) return;
    const timer = setTimeout(() => {
      calls.hangup(dialledId, dialledAccount).catch(() => {});
      audio.current?.stop();
      audio.current = null;
      clear();
      message.warning("Panggilan tidak tersambung");
    }, 60_000);
    return () => clearTimeout(timer);
  }, [dialing, dialledId, dialledAccount, clear, message]);

  useEffect(unlockRingtone, []);

  useEffect(() => {
    if (!ringing) return;
    return startRingtone();
  }, [ringing]);

  useEffect(() => {
    if (!takenByOther) return;
    const timer = setTimeout(clear, 4_000);
    return () => clearTimeout(timer);
  }, [takenByOther, clear]);

  useEffect(() => {
    if (!call?.mine) return;
    const timer = setInterval(() => setNow(Date.now()), 1_000);
    return () => clearInterval(timer);
  }, [call?.mine]);

  // The call ended, from either side: let go of the microphone.
  useEffect(() => {
    if (!ended) return;
    if (audio.current) {
      audio.current.stop();
      audio.current = null;
      message.info("Panggilan selesai");
    }
    setMuted(false);
  }, [ended, message]);

  if (!call) return null;

  const answer = async () => {
    setBusy(true);
    try {
      await calls.answer(call.callId, call.accountId);
      claim(call.callId);
      audio.current = await startCallAudio(call.callId, () =>
        message.warning("Audio panggilan terputus"),
      );
    } catch (err) {
      if (isAxiosError(err) && err.response?.status === 409) {
        message.info("Panggilan sudah diangkat CS lain");
      } else if (err instanceof DOMException) {
        message.error("Mikrofon tidak bisa dipakai: izinkan akses mikrofon");
        await calls.hangup(call.callId, call.accountId).catch(() => {});
      } else {
        message.error("Gagal mengangkat panggilan");
      }
    } finally {
      setBusy(false);
    }
  };

  const reject = async () => {
    await calls.reject(call.callId, call.accountId).catch(() => {});
    clear();
  };

  const hangup = async () => {
    await calls.hangup(call.callId, call.accountId).catch(() => {});
  };

  const toggleMute = () => {
    audio.current?.setMuted(!muted);
    setMuted(!muted);
  };

  const who = call.name ? `${call.name} (+${call.phone})` : `+${call.phone}`;

  return (
    <Card
      size="small"
      style={{
        position: "fixed",
        right: 24,
        bottom: 24,
        zIndex: 1100,
        width: 320,
        boxShadow: "0 8px 24px rgba(0,0,0,0.18)",
      }}
      title={
        <Space>
          <PhoneOutlined />
          {dialing
            ? "Memanggil…"
            : call.mine
              ? "Sedang bicara"
              : takenByOther
                ? "Panggilan diangkat"
                : "Panggilan WhatsApp masuk"}
        </Space>
      }
    >
      <Space direction="vertical" style={{ width: "100%" }}>
        <Typography.Text strong>{who}</Typography.Text>
        {call.conversationId && (
          <Link to={`/cs?conversation=${call.conversationId}`}>
            Buka percakapan
          </Link>
        )}
        {takenByOther && (
          <Typography.Text type="secondary">
            Diangkat oleh {call.agent}
          </Typography.Text>
        )}
        {ringing && (
          <Space>
            <Button
              type="primary"
              icon={<PhoneOutlined />}
              loading={busy}
              onClick={answer}
            >
              Angkat
            </Button>
            <Button danger onClick={reject} disabled={busy}>
              Tolak
            </Button>
          </Space>
        )}
        {call.mine && (
          <Space>
            <Typography.Text>
              {call.answeredAt
                ? formatDuration(now - call.answeredAt)
                : dialing
                  ? "Berdering…"
                  : "Menyambungkan…"}
            </Typography.Text>
            <Button
              icon={muted ? <AudioMutedOutlined /> : <AudioOutlined />}
              onClick={toggleMute}
              aria-pressed={muted}
            >
              {muted ? "Bunyikan" : "Bisukan"}
            </Button>
            <Button danger icon={<StopOutlined />} onClick={hangup}>
              Tutup
            </Button>
          </Space>
        )}
      </Space>
    </Card>
  );
}
