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

/** One note of the ringtone: when, in eighth-note beats from the start, and
 * which voice plays it. */
export interface RingNote {
  hertz: number;
  start: number;
  beats: number;
  voice: "melody" | "bass" | "chord";
}

/** The Nokia tune (Tárrega's Gran Vals, bars 13-16): hertz and eighth-note
 * beats. */
const MELODY: ReadonlyArray<readonly [number, number]> = [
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

const E7 = [207.65, 246.94, 293.66]; // G#3 B3 D4
const A_MAJOR = [220.0, 277.18, 329.63]; // A3 C#4 E4

/** The waltz under the tune, one 3/4 bar (six eighths) each: a bass note on
 * the first beat, the chord on the second and third. */
const BARS: ReadonlyArray<{ bass: number; chord: number[] }> = [
  { bass: 164.81, chord: E7 }, // E2
  { bass: 123.47, chord: E7 }, // B2
  { bass: 110.0, chord: A_MAJOR }, // A2
  { bass: 110.0, chord: A_MAJOR },
];

/** Every note of one play of the ringtone, melody and accompaniment. */
export function ringtoneNotes(): RingNote[] {
  const notes: RingNote[] = [];
  let start = 0;
  for (const [hertz, beats] of MELODY) {
    notes.push({ hertz, start, beats, voice: "melody" });
    start += beats;
  }
  BARS.forEach((bar, i) => {
    const barStart = i * 6;
    notes.push({ hertz: bar.bass, start: barStart, beats: 2, voice: "bass" });
    for (const beat of [2, 4]) {
      for (const hertz of bar.chord) {
        notes.push({
          hertz,
          start: barStart + beat,
          beats: 1.5,
          voice: "chord",
        });
      }
    }
  });
  return notes;
}

/** How each voice sounds: the melody a soft bell (a triangle with a quiet sine
 * an octave up), the bass a round sine, the chords a quiet triangle. */
const VOICES: Record<
  RingNote["voice"],
  { layers: [OscillatorType, number, number][] }
> = {
  melody: {
    layers: [
      ["triangle", 1, 0.55],
      ["sine", 2, 0.18],
    ],
  },
  bass: { layers: [["sine", 1, 0.5]] },
  chord: { layers: [["triangle", 1, 0.09]] },
};

/** An eighth note at the tune's usual 180 beats a minute. */
const BEAT_SECONDS = 60 / 180 / 2;
/** Silence between one play of the tune and the next. */
const RING_PAUSE_SECONDS = 1.2;
const RING_BEATS = 24;

function playNote(
  context: AudioContext,
  out: AudioNode,
  note: RingNote,
  at: number,
) {
  const length = note.beats * BEAT_SECONDS;
  for (const [type, multiple, level] of VOICES[note.voice].layers) {
    const tone = context.createOscillator();
    const envelope = context.createGain();
    tone.type = type;
    tone.frequency.value = note.hertz * multiple;
    // Struck, then fading: an instrument, not a beep. The short attack also
    // keeps a note from clicking as it starts.
    envelope.gain.setValueAtTime(0, at);
    envelope.gain.linearRampToValueAtTime(level, at + 0.01);
    envelope.gain.exponentialRampToValueAtTime(level * 0.35, at + length * 0.8);
    envelope.gain.linearRampToValueAtTime(0, at + length);
    tone.connect(envelope).connect(out);
    tone.start(at);
    tone.stop(at + length);
  }
}

/** Plays the Nokia tune with its waltz accompaniment over and over until
 * stopped. Synthesised here, so there is no sound file to ship. */
export function startRingtone(): () => void {
  const context = ringAudio();
  void context.resume();
  // Everything rings through this one node, so stopping is one disconnect
  // rather than chasing every note already scheduled.
  const out = context.createGain();
  out.gain.value = 0.35;
  out.connect(context.destination);
  const notes = ringtoneNotes();

  let timer = 0;
  const loop = () => {
    const at = context.currentTime + 0.05;
    for (const note of notes)
      playNote(context, out, note, at + note.start * BEAT_SECONDS);
    timer = window.setTimeout(
      loop,
      (RING_BEATS * BEAT_SECONDS + RING_PAUSE_SECONDS) * 1000,
    );
  };
  loop();
  return () => {
    window.clearTimeout(timer);
    out.disconnect();
  };
}
