package calls

import (
	"context"
	"encoding/binary"
	"sync/atomic"
	"time"

	"github.com/tikman/olt-provisioning/internal/models"
	"github.com/tikman/olt-provisioning/internal/wa"
	voip "github.com/w3nder/whatsmeow-voip"
	"go.uber.org/zap"
)

// hangupTimeout bounds the goodbye sent when this process shuts down mid-call.
const hangupTimeout = 3 * time.Second

// bridge carries the call's audio between WhatsApp and the CS's browser, by way
// of Redis and the api, until the call ends. answered says, at the end, whether
// anyone ever spoke: an outgoing call the customer never picked up ends here
// too.
func (d *Desk) bridge(id string, handle *voip.CallHandle, audio *voip.PCMAudio, answered *atomic.Bool) {
	ctx, cancel := context.WithCancel(d.ctx)
	go d.uplink(ctx, id, audio)
	go d.downlink(ctx, id, audio)

	select {
	case <-handle.Ended():
	case <-d.ctx.Done():
		// Shutting down: tell the customer, or their phone shows the call up
		// until it times out on its own.
		bye, done := context.WithTimeout(context.Background(), hangupTimeout)
		handle.Terminate(bye)
		done()
	}
	cancel()
	audio.Close()

	d.release()
	status := models.CallStatusCompleted
	if !answered.Load() {
		status = models.CallStatusUnanswered
	}
	d.finish(id, status)
	d.announce(id, wa.CallEnded, wa.Event{})
}

// uplink plays the CS's microphone to the customer.
func (d *Desk) uplink(ctx context.Context, id string, audio *voip.PCMAudio) {
	sub := d.redis.Subscribe(ctx, wa.CallUpChannel(id))
	defer func() { _ = sub.Close() }()
	for msg := range sub.Channel() {
		frame, ok := decodeFrame([]byte(msg.Payload))
		if !ok {
			continue
		}
		if err := audio.WriteFrame(ctx, frame); err != nil {
			return
		}
	}
}

// downlink sends the customer's voice to the CS.
func (d *Desk) downlink(ctx context.Context, id string, audio *voip.PCMAudio) {
	channel := wa.CallDownChannel(id)
	for {
		frame, err := audio.ReadFrame(ctx)
		if err != nil {
			return
		}
		if err := d.redis.Publish(ctx, channel, encodeFrame(frame)).Err(); err != nil {
			d.logger.Warn("Could not relay call audio", zap.Error(err))
		}
	}
}

func encodeFrame(frame []int16) []byte {
	out := make([]byte, len(frame)*2)
	for i, s := range frame {
		binary.LittleEndian.PutUint16(out[i*2:], uint16(s))
	}
	return out
}

// decodeFrame refuses anything but one whole frame: the library rejects any
// other size, and a short frame from a misbehaving browser is better dropped.
func decodeFrame(b []byte) ([]int16, bool) {
	if len(b) != wa.CallFrameBytes {
		return nil, false
	}
	frame := make([]int16, len(b)/2)
	for i := range frame {
		frame[i] = int16(binary.LittleEndian.Uint16(b[i*2:]))
	}
	return frame, true
}
