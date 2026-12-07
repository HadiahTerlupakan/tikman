package calls

import (
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/tikman/olt-provisioning/internal/models"
	"github.com/tikman/olt-provisioning/internal/wa"
	voip "github.com/w3nder/whatsmeow-voip"
	"go.uber.org/zap"
)

// pickupPoll is how often a dialled call is checked for the customer picking
// up. The library has an event for it, but polling one flag keeps the desk off
// its event mailbox, which only one reader may drain.
const pickupPoll = 300 * time.Millisecond

// Dial calls phone (digits with the country code) for the CS named agent.
// id was chosen by the api, so the CS's browser is already listening on the
// call's audio channels when WhatsApp connects it.
func (d *Desk) Dial(id, phone string, agentID *uuid.UUID, agent string) {
	peer, err := voip.ParseTarget(phone)
	if err != nil || !d.reserve(id) {
		// A bad number or a busy line: either way this call never happens.
		d.announce(id, wa.CallEnded, wa.Event{})
		return
	}
	who := d.customer(peer)
	d.record(id, models.CallOutgoing, models.CallStatusRinging, who, agentID, agent)

	audio := voip.NewPCMAudio(bufferedFrames, bufferedFrames)
	handle, err := d.voip.CallDirect(d.ctx, peer, voip.CallOptions{AudioSource: audio, AudioSink: audio})
	if err != nil {
		d.logger.Error("Could not place a WhatsApp call", zap.String("call_id", id), zap.Error(err))
		audio.Close()
		d.release()
		d.finish(id, models.CallStatusFailed)
		d.announce(id, wa.CallEnded, wa.Event{})
		return
	}
	d.hold(handle)
	who.Agent = agent
	d.announce(id, wa.CallDialing, who)

	var answered atomic.Bool
	go d.watchPickup(id, handle, agentID, agent, &answered)
	go d.bridge(id, handle, audio, &answered)
}

// watchPickup marks the call answered once the customer picks up, and hangs
// up if they have not after ringTimeout.
func (d *Desk) watchPickup(id string, handle *voip.CallHandle, agentID *uuid.UUID, agent string, answered *atomic.Bool) {
	tick := time.NewTicker(pickupPoll)
	defer tick.Stop()
	deadline := time.After(ringTimeout)
	for {
		select {
		case <-handle.Ended():
			return
		case <-d.ctx.Done():
			return
		case <-deadline:
			handle.Terminate(d.ctx)
			return
		case <-tick.C:
			if handle.MediaConnected() {
				answered.Store(true)
				d.answered(id, agentID, agent)
				d.announce(id, wa.CallAnswered, wa.Event{Agent: agent})
				return
			}
		}
	}
}
