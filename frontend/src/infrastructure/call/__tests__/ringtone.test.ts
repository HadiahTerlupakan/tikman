import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// jsdom has no Web Audio: a fake that records what the ringtone schedules.
const started: number[] = [];
let resumed = 0;
let outDisconnected = 0;

class FakeParam {
  value = 0;
  setValueAtTime() {}
  linearRampToValueAtTime() {}
  exponentialRampToValueAtTime() {}
}
class FakeNode {
  gain = new FakeParam();
  frequency = new FakeParam();
  type = "";
  connect<T>(next: T): T {
    return next;
  }
  disconnect() {
    outDisconnected++;
  }
  start(at: number) {
    started.push(at);
  }
  stop() {}
}
class FakeContext {
  currentTime = 0;
  destination = new FakeNode();
  createGain() {
    return new FakeNode();
  }
  createOscillator() {
    return new FakeNode();
  }
  resume() {
    resumed++;
    return Promise.resolve();
  }
}

describe("ringtone", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    vi.stubGlobal("AudioContext", FakeContext);
    started.length = 0;
    resumed = 0;
    outDisconnected = 0;
  });
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  it("is polyphonic: the tune over a bass and chords, all in time", async () => {
    const { ringtoneNotes } = await import("../ringtone");
    const notes = ringtoneNotes();
    const melody = notes.filter((n) => n.voice === "melody");
    expect(melody).toHaveLength(13);
    expect(melody[0].hertz).toBeCloseTo(1318.51); // starts on E6
    // The closing A lands on the downbeat of the fourth waltz bar (six
    // eighths a bar), with the waltz's bass under it.
    const last = melody[melody.length - 1];
    expect(last.start).toBe(18);
    expect(
      notes.some((n) => n.voice === "bass" && n.start === last.start),
    ).toBe(true);
    // Bass and melody start together: more than one note sounds at once.
    expect(notes.filter((n) => n.start === 0).map((n) => n.voice)).toEqual(
      expect.arrayContaining(["melody", "bass"]),
    );
    expect(notes.filter((n) => n.voice === "chord")).toHaveLength(24);
  });

  it("rings again after a pause and goes quiet when stopped", async () => {
    const { startRingtone, ringtoneNotes } = await import("../ringtone");
    const oscillators = ringtoneNotes().reduce(
      (sum, n) => sum + (n.voice === "melody" ? 2 : 1),
      0,
    );
    const stop = startRingtone();
    expect(started).toHaveLength(oscillators);
    expect(resumed).toBeGreaterThan(0);

    vi.advanceTimersByTime(6_000);
    expect(started).toHaveLength(oscillators * 2);

    stop();
    expect(outDisconnected).toBe(1);
    vi.advanceTimersByTime(20_000);
    expect(started).toHaveLength(oscillators * 2);
  });

  it("opens the audio on the first click, once", async () => {
    const { unlockRingtone } = await import("../ringtone");
    unlockRingtone();
    window.dispatchEvent(new Event("pointerdown"));
    window.dispatchEvent(new Event("keydown"));
    expect(resumed).toBe(1);
  });
});
