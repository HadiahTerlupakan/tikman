import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// jsdom has no Web Audio: a fake that records what the ringtone schedules.
const started: number[] = [];
let resumed = 0;
let outDisconnected = 0;

class FakeParam {
  value = 0;
  setValueAtTime() {}
  linearRampToValueAtTime() {}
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

  it("plays the whole Nokia tune, again after a pause, and goes quiet when stopped", async () => {
    const { startRingtone, NOKIA_TUNE } = await import("../callAudio");
    const stop = startRingtone();
    expect(started).toHaveLength(NOKIA_TUNE.length);
    // Notes in order, each after the last.
    expect([...started].sort((a, b) => a - b)).toEqual(started);
    expect(resumed).toBeGreaterThan(0);

    vi.advanceTimersByTime(6_000);
    expect(started).toHaveLength(NOKIA_TUNE.length * 2);

    stop();
    expect(outDisconnected).toBe(1);
    vi.advanceTimersByTime(20_000);
    expect(started).toHaveLength(NOKIA_TUNE.length * 2);
  });

  it("opens the audio on the first click, once", async () => {
    const { unlockRingtone } = await import("../callAudio");
    unlockRingtone();
    window.dispatchEvent(new Event("pointerdown"));
    window.dispatchEvent(new Event("keydown"));
    expect(resumed).toBe(1);
  });
});
