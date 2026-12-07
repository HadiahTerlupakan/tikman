import { API_ENDPOINTS } from "../http/endpoints";
import { env } from "@/shared/config/env";

/** The rate a WhatsApp call speaks; the server only takes frames at it. */
const CALL_SAMPLE_RATE = 16_000;
/** One 60 ms frame of s16le, what a muted microphone sends instead. */
const SILENT_FRAME_BYTES = 960 * 2;

export interface CallAudio {
  setMuted: (muted: boolean) => void;
  stop: () => void;
}

function audioSocketUrl(callId: string): string {
  const path = API_ENDPOINTS.CS_CALL_AUDIO(callId);
  const base = env.apiUrl || window.location.origin;
  return base.replace(/^http/, "ws") + path;
}

/**
 * Connects this browser's microphone and speaker to an answered call.
 *
 * shortcut: the AudioContext runs at 16 kHz so nothing has to resample. Chrome
 * and Edge allow a microphone into such a context; Firefox refuses it. Add a
 * resampler to the worklet if the CS team needs Firefox.
 */
export async function startCallAudio(
  callId: string,
  onClosed: () => void,
): Promise<CallAudio> {
  const stream = await navigator.mediaDevices.getUserMedia({
    audio: { echoCancellation: true, noiseSuppression: true, channelCount: 1 },
  });
  const context = new AudioContext({ sampleRate: CALL_SAMPLE_RATE });
  try {
    await context.audioWorklet.addModule("/call-worklet.js");
  } catch (err) {
    stream.getTracks().forEach((track) => track.stop());
    await context.close();
    throw err;
  }
  const bridge = new AudioWorkletNode(context, "call-bridge", {
    outputChannelCount: [1],
  });
  context.createMediaStreamSource(stream).connect(bridge);
  bridge.connect(context.destination);

  const socket = new WebSocket(audioSocketUrl(callId));
  socket.binaryType = "arraybuffer";
  let muted = false;
  let stopped = false;

  bridge.port.onmessage = (event: MessageEvent<ArrayBuffer>) => {
    if (socket.readyState !== WebSocket.OPEN) return;
    socket.send(muted ? new ArrayBuffer(SILENT_FRAME_BYTES) : event.data);
  };
  socket.onmessage = (event: MessageEvent<ArrayBuffer>) => {
    bridge.port.postMessage(event.data, [event.data]);
  };

  const stop = () => {
    if (stopped) return;
    stopped = true;
    socket.close();
    stream.getTracks().forEach((track) => track.stop());
    void context.close();
  };
  socket.onclose = () => {
    const unexpected = !stopped;
    stop();
    if (unexpected) onClosed();
  };

  return { setMuted: (value) => (muted = value), stop };
}

/** Rings twice every three seconds until stopped. Built from an oscillator so
 * there is no sound file to ship. */
export function startRingtone(): () => void {
  const context = new AudioContext();
  const ring = () => {
    for (const offset of [0, 0.4]) {
      const tone = context.createOscillator();
      const gain = context.createGain();
      tone.frequency.value = 440;
      gain.gain.value = 0.15;
      tone.connect(gain).connect(context.destination);
      const at = context.currentTime + offset;
      tone.start(at);
      tone.stop(at + 0.3);
    }
  };
  ring();
  const timer = setInterval(ring, 3_000);
  return () => {
    clearInterval(timer);
    void context.close();
  };
}
