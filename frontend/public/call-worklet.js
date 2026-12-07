// Audio for a WhatsApp voice call, run on the audio thread. The context runs at
// 16 kHz, the rate the call speaks, so samples pass through unresampled.
//
// Microphone: cut into 960-sample (60 ms) s16le frames, the only size the
// server accepts, and posted to the page to send.
// Speaker: frames the page posts are queued and played; an empty queue plays
// silence rather than stalling.
const FRAME = 960;
// 480 ms. Past that the CS would hear the customer late for the rest of the
// call, so the oldest audio is dropped instead.
const MAX_QUEUED = 8 * FRAME;

class CallBridge extends AudioWorkletProcessor {
  constructor() {
    super();
    this.mic = new Int16Array(FRAME);
    this.micLength = 0;
    this.queue = [];
    this.queued = 0;
    this.head = null;
    this.headPos = 0;
    this.port.onmessage = (event) => this.enqueue(new Int16Array(event.data));
  }

  enqueue(pcm) {
    const samples = new Float32Array(pcm.length);
    for (let i = 0; i < pcm.length; i++) samples[i] = pcm[i] / 32768;
    this.queue.push(samples);
    this.queued += samples.length;
    while (this.queued > MAX_QUEUED && this.queue.length > 1) {
      this.queued -= this.queue.shift().length;
    }
  }

  capture(input) {
    for (let i = 0; i < input.length; i++) {
      const s = Math.max(-1, Math.min(1, input[i]));
      this.mic[this.micLength++] = s < 0 ? s * 32768 : s * 32767;
      if (this.micLength === FRAME) {
        this.port.postMessage(this.mic.buffer, [this.mic.buffer]);
        this.mic = new Int16Array(FRAME);
        this.micLength = 0;
      }
    }
  }

  play(output) {
    for (let i = 0; i < output.length; i++) {
      if (!this.head || this.headPos >= this.head.length) {
        this.head = this.queue.shift() || null;
        this.headPos = 0;
        if (!this.head) {
          output.fill(0, i);
          return;
        }
        this.queued -= this.head.length;
      }
      output[i] = this.head[this.headPos++];
    }
  }

  process(inputs, outputs) {
    const input = inputs[0] && inputs[0][0];
    if (input) this.capture(input);
    this.play(outputs[0][0]);
    return true;
  }
}

registerProcessor("call-bridge", CallBridge);
