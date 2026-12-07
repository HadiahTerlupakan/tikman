// Package calls lets a CS answer and place WhatsApp voice calls from the
// browser. It is its own package, imported only by cmd/wa, because the VoIP
// library needs cgo and libopus and the api image is built without cgo.
//
// This rides on whatsmeow-voip, an unofficial reimplementation of WhatsApp's
// calling. It can break with any WhatsApp update, and it puts the number at
// the same risk of a ban as the rest of this unofficial session.
package calls

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/tikman/olt-provisioning/internal/models"
	"github.com/tikman/olt-provisioning/internal/services"
	"github.com/tikman/olt-provisioning/internal/wa"
	voip "github.com/w3nder/whatsmeow-voip"
	"github.com/w3nder/whatsmeow-voip/signaling"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
	"go.uber.org/zap"
)

// ringTimeout is how long a call rings, either way, before it counts as not
// answered. Below WhatsApp's own ring time, so it is this side that ends it
// and nobody is left ringing into nothing.
const ringTimeout = 45 * time.Second

// Frames buffered each way. Eight is 480 ms: enough to ride out Redis or
// network jitter, short enough that a stall does not build a lasting delay.
const bufferedFrames = 8

// announcer is what the desk needs of a wa.Publisher.
type announcer interface {
	Publish(ctx context.Context, event wa.Event) error
}

// ringing is an incoming call every CS browser is ringing for.
type ringing struct {
	id    string
	call  *signaling.IncomingCall
	timer *time.Timer
}

// Desk answers and places one number's calls, one at a time: a second call
// while the line is busy is declined, the way a busy phone would be.
type Desk struct {
	ctx           context.Context
	accountID     uuid.UUID
	voip          *voip.Client
	redis         *redis.Client
	publisher     announcer
	conversations *services.CSConversationService
	history       *services.CSCallService
	logger        *zap.Logger
	// reject is voip.Client.Reject, a field so the ring bookkeeping can be
	// tested without a WhatsApp connection.
	reject func(ctx context.Context, call *signaling.IncomingCall) error

	mu      sync.Mutex
	ringing *ringing
	// activeID holds the line from the moment a call is answered or dialled;
	// active is its handle once WhatsApp has handed one back.
	activeID string
	active   *voip.CallHandle
}

// Deps are what a Desk shares with the rest of its session.
type Deps struct {
	Redis         *redis.Client
	Publisher     announcer
	Conversations *services.CSConversationService
	History       *services.CSCallService
	Logger        *zap.Logger
}

// New hooks the number's call stanzas. It must run before the session
// connects: whatsmeow-voip refuses to hook a connected client.
func New(ctx context.Context, client *whatsmeow.Client, accountID uuid.UUID, deps Deps) (*Desk, error) {
	v, err := voip.New(client, voip.Options{})
	if err != nil {
		return nil, err
	}
	d := &Desk{
		ctx: ctx, accountID: accountID, voip: v, redis: deps.Redis, publisher: deps.Publisher,
		conversations: deps.Conversations, history: deps.History, logger: deps.Logger,
		reject: v.Reject,
	}
	v.OnIncomingOffer(client, d.offer)
	client.AddEventHandler(d.event)
	return d, nil
}

// offer runs inside whatsmeow's event dispatch, so nothing here may wait on
// the network.
func (d *Desk) offer(incoming *signaling.IncomingCall) {
	offer, ok := offerOf(incoming)
	// Group calls are left to the phone: one CS cannot speak for a group call.
	if !ok || offer.GroupJID != nil {
		return
	}
	caller := d.caller(incoming, offer)

	d.mu.Lock()
	busy := d.ringing != nil || d.activeID != ""
	if !busy {
		d.ringing = &ringing{id: offer.CallID, call: incoming}
		d.ringing.timer = time.AfterFunc(ringTimeout, func() { d.ringOut(offer.CallID) })
	}
	d.mu.Unlock()

	if busy {
		// Still worth a row: it is a customer who needs calling back.
		d.record(offer.CallID, models.CallIncoming, models.CallStatusMissed, caller, nil, "")
		d.finish(offer.CallID, models.CallStatusMissed)
		go d.decline(incoming)
		d.announce(offer.CallID, wa.CallMissed, wa.Event{})
		return
	}
	d.record(offer.CallID, models.CallIncoming, models.CallStatusRinging, caller, nil, "")
	d.announce(offer.CallID, wa.CallRinging, caller)
}

// event watches for the customer hanging up while the browsers still ring.
func (d *Desk) event(raw any) {
	incoming, ok := raw.(*signaling.IncomingCall)
	if !ok {
		return
	}
	id, ok := terminatedID(incoming)
	if !ok {
		return
	}
	if d.take(id) != nil {
		d.finish(id, models.CallStatusMissed)
		d.announce(id, wa.CallMissed, wa.Event{})
	}
}

// ringOut declines a call nobody answered in time.
func (d *Desk) ringOut(id string) {
	r := d.take(id)
	if r == nil {
		return
	}
	d.decline(r.call)
	d.finish(id, models.CallStatusMissed)
	d.announce(id, wa.CallMissed, wa.Event{})
}

// Reject declines a ringing call on a CS's word.
func (d *Desk) Reject(id string) {
	r := d.take(id)
	if r == nil {
		return
	}
	d.decline(r.call)
	d.finish(id, models.CallStatusRejected)
	d.announce(id, wa.CallEnded, wa.Event{})
}

// Accept answers a ringing call for the CS named agent and bridges its audio
// until either side hangs up.
func (d *Desk) Accept(id string, agentID *uuid.UUID, agent string) {
	r := d.take(id)
	if r == nil || !d.reserve(id) {
		// Rang out or the customer hung up between the click and now.
		d.announce(id, wa.CallEnded, wa.Event{})
		return
	}

	audio := voip.NewPCMAudio(bufferedFrames, bufferedFrames)
	opts := voip.AcceptOptions{CallOptions: voip.CallOptions{AudioSource: audio, AudioSink: audio}}
	handle, err := d.voip.Accept(d.ctx, r.call, opts)
	if err != nil {
		d.logger.Error("Could not answer a WhatsApp call", zap.String("call_id", id), zap.Error(err))
		audio.Close()
		d.release()
		d.finish(id, models.CallStatusFailed)
		d.announce(id, wa.CallEnded, wa.Event{})
		return
	}

	d.hold(handle)
	d.answered(id, agentID, agent)
	d.announce(id, wa.CallAnswered, wa.Event{Agent: agent})
	var answered atomic.Bool
	answered.Store(true)
	go d.bridge(id, handle, audio, &answered)
}

// Hangup ends the call that is up, if it is the one named.
func (d *Desk) Hangup(id string) {
	d.mu.Lock()
	handle := d.active
	if d.activeID != id {
		handle = nil
	}
	d.mu.Unlock()
	if handle != nil {
		handle.Terminate(d.ctx)
	}
}

// take removes the ringing call named id, nil when it is not the one ringing.
func (d *Desk) take(id string) *ringing {
	d.mu.Lock()
	defer d.mu.Unlock()
	r := d.ringing
	if r == nil || r.id != id {
		return nil
	}
	d.ringing = nil
	if r.timer != nil {
		r.timer.Stop()
	}
	return r
}

// reserve claims the line for call id, false when another call holds it.
func (d *Desk) reserve(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.activeID != "" || d.ringing != nil {
		return false
	}
	d.activeID = id
	return true
}

func (d *Desk) hold(handle *voip.CallHandle) {
	d.mu.Lock()
	d.active = handle
	d.mu.Unlock()
}

func (d *Desk) release() {
	d.mu.Lock()
	d.active, d.activeID = nil, ""
	d.mu.Unlock()
}

func (d *Desk) decline(call *signaling.IncomingCall) {
	if err := d.reject(d.ctx, call); err != nil {
		d.logger.Warn("Could not decline a WhatsApp call", zap.Error(err))
	}
}

// caller says who is ringing, and which thread is theirs when they have one,
// so the CS can see whom they are about to answer.
func (d *Desk) caller(incoming *signaling.IncomingCall, offer signaling.OfferAction) wa.Event {
	jid := incoming.From.ToNonAD()
	if offer.CallerPN != nil {
		jid = offer.CallerPN.ToNonAD()
	}
	event := d.customer(jid)
	if incoming.Notify != nil {
		event.SenderName = *incoming.Notify
	}
	return event
}

// customer describes the person on a number: their number, and their thread
// and name when they have written before.
func (d *Desk) customer(jid types.JID) wa.Event {
	event := wa.Event{Phone: jid.User}
	conv, err := d.conversations.FindByPeer(d.accountID, jid.String())
	if err != nil {
		d.logger.Warn("Could not look up the customer's thread", zap.Error(err))
	}
	if conv != nil {
		event.ConversationID = conv.ID.String()
		event.SenderName = conv.CustomerName
	}
	return event
}

// announce tells every CS browser where a call stands. event carries the
// details of that state, if any.
func (d *Desk) announce(id, state string, event wa.Event) {
	event.Type = wa.EventCall
	event.CallID = id
	event.CallState = state
	event.WAAccountID = d.accountID.String()
	if err := d.publisher.Publish(d.ctx, event); err != nil {
		d.logger.Warn("Could not announce a WhatsApp call", zap.String("state", state), zap.Error(err))
	}
}

func offerOf(incoming *signaling.IncomingCall) (signaling.OfferAction, bool) {
	switch action := incoming.Action.(type) {
	case signaling.OfferAction:
		return action, true
	case *signaling.OfferAction:
		if action != nil {
			return *action, true
		}
	}
	return signaling.OfferAction{}, false
}

func terminatedID(incoming *signaling.IncomingCall) (string, bool) {
	switch action := incoming.Action.(type) {
	case signaling.TerminateAction:
		return action.CallID, true
	case *signaling.TerminateAction:
		if action != nil {
			return action.CallID, true
		}
	}
	return "", false
}
