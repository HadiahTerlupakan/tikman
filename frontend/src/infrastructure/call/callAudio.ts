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

/**
 * The ringtone's one AudioContext. Chrome holds back sound from a page until
 * someone has clicked or typed on it, and a context made when a call rings,
 * with nobody touching the page, can stay silent. This one is made and resumed
 * on the CS's first click or key press, so it is already playing by the time
 * a customer calls.
 */
let ringContext: AudioContext | null = null;

function ringAudio(): AudioContext {
  ringContext ??= new AudioContext();
  return ringContext;
}

/** Opens the ringtone's audio on the first click or key press. Call once at
 * startup. */
export function unlockRingtone(): void {
  const unlock = () => {
    void ringAudio().resume();
    window.removeEventListener("pointerdown", unlock);
    window.removeEventListener("keydown", unlock);
  };
  window.addEventListener("pointerdown", unlock);
  window.addEventListener("keydown", unlock);
}

/** The Nokia tune (Tárrega's Gran Vals, bars 13-16): hertz and beats, one beat
 * an eighth note. */
export const NOKIA_TUNE: ReadonlyArray<readonly [number, number]> = [
  [1318.51, 1], // E6
  [1174.66, 1], // D6
  [739.99, 2], // F#5
  [830.61, 2], // G#5
  [1108.73, 1], // C#6
  [987.77, 1], // B5
  [587.33, 2], // D5
  [659.25, 2], // E5
  [987.77, 1], // B5
  [880.0, 1], // A5
  [554.37, 2], // C#5
  [659.25, 2], // E5
  [880.0, 4], // A5
];

/** An eighth note at the tune's usual 180 beats a minute. */
const BEAT_SECONDS = 60 / 180 / 2;
/** Silence between one play of the tune and the next. */
const RING_PAUSE_SECONDS = 1.2;

/** Plays the Nokia tune over and over until stopped. Built from an
 * oscillator, so there is no sound file to ship. */
export function startRingtone(): () => void {
  const context = ringAudio();
  void context.resume();
  // Everything rings through this one node, so stopping is one disconnect
  // rather than chasing every note already scheduled.
  const out = context.createGain();
  out.gain.value = 0.12;
  out.connect(context.destination);

  const play = () => {
    let at = context.currentTime + 0.05;
    for (const [hertz, beats] of NOKIA_TUNE) {
      const length = beats * BEAT_SECONDS;
      const tone = context.createOscillator();
      const envelope = context.createGain();
      tone.type = "square";
      tone.frequency.value = hertz;
      // Short fade in and out: a square wave cut off sharply clicks.
      envelope.gain.setValueAtTime(0, at);
      envelope.gain.linearRampToValueAtTime(1, at + 0.01);
      envelope.gain.setValueAtTime(1, at + length * 0.85);
      envelope.gain.linearRampToValueAtTime(0, at + length * 0.95);
      tone.connect(envelope).connect(out);
      tone.start(at);
      tone.stop(at + length);
      at += length;
    }
    return at - context.currentTime;
  };

  let timer = 0;
  const loop = () => {
    const seconds = play();
    timer = window.setTimeout(loop, (seconds + RING_PAUSE_SECONDS) * 1000);
  };
  loop();
  return () => {
    window.clearTimeout(timer);
    out.disconnect();
  };
}
