package calls

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
	"github.com/tikman/olt-provisioning/internal/services"
	"github.com/tikman/olt-provisioning/internal/wa"
	voip "github.com/w3nder/whatsmeow-voip"
	"github.com/w3nder/whatsmeow-voip/signaling"
	"go.mau.fi/whatsmeow/types"
	"go.uber.org/zap"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type recorder struct {
	mu       sync.Mutex
	events   []wa.Event
	declined []string
}

func (r *recorder) Publish(_ context.Context, event wa.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event)
	return nil
}

func (r *recorder) states() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, len(r.events))
	for i, e := range r.events {
		out[i] = e.CallState
	}
	return out
}

func (r *recorder) declinedIDs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.declined...)
}

func newDesk(t *testing.T) (*Desk, *recorder, *models.CSConversation) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	require.NoError(t, err)
	require.NoError(t, models.AutoMigrate(db))
	account := models.WAAccount{Label: "CS", Status: models.WAAccountConnected}
	require.NoError(t, db.Create(&account).Error)
	conversations := services.NewCSConversationService(db)
	conv, err := conversations.FindOrCreate(services.IncomingPeer{
		WAAccountID: account.ID, JID: "628111@s.whatsapp.net", Phone: "628111", Name: "Budi",
	})
	require.NoError(t, err)

	rec := &recorder{}
	d := &Desk{
		ctx: context.Background(), accountID: account.ID, publisher: rec,
		conversations: conversations, history: services.NewCSCallService(db), logger: zap.NewNop(),
	}
	d.reject = func(_ context.Context, call *signaling.IncomingCall) error {
		id, _ := offerOf(call)
		rec.mu.Lock()
		rec.declined = append(rec.declined, id.CallID)
		rec.mu.Unlock()
		return nil
	}
	return d, rec, conv
}

// history answers how each recorded call stands, by call id.
func history(t *testing.T, d *Desk) map[string]models.CSCallStatus {
	calls, err := d.history.List("", 0)
	require.NoError(t, err)
	out := map[string]models.CSCallStatus{}
	for _, c := range calls {
		out[c.CallID] = c.Status
	}
	return out
}

func call(id string, action signaling.CallAction) *signaling.IncomingCall {
	from := types.NewJID("628111", types.DefaultUserServer)
	c := signaling.NewIncomingCallForTest(from, "stanza-"+id, time.Now(), action)
	return &c
}

func offer(id string) *signaling.IncomingCall {
	return call(id, signaling.OfferAction{CallRef: signaling.CallRef{CallID: id}})
}

func TestOfferRingsWithTheCallersThread(t *testing.T) {
	d, rec, conv := newDesk(t)
	d.offer(offer("A1"))

	require.Len(t, rec.events, 1)
	got := rec.events[0]
	assert.Equal(t, wa.EventCall, got.Type)
	assert.Equal(t, wa.CallRinging, got.CallState)
	assert.Equal(t, "A1", got.CallID)
	assert.Equal(t, "628111", got.Phone)
	assert.Equal(t, conv.ID.String(), got.ConversationID)

	calls, err := d.history.List("", 0)
	require.NoError(t, err)
	require.Len(t, calls, 1)
	assert.Equal(t, models.CallIncoming, calls[0].Direction)
	assert.Equal(t, models.CallStatusRinging, calls[0].Status)
	assert.Equal(t, "Budi", calls[0].CustomerName)
	assert.Equal(t, conv.ID, *calls[0].ConversationID)
}

func TestSecondCallWhileRingingIsDeclined(t *testing.T) {
	d, rec, _ := newDesk(t)
	d.offer(offer("A1"))
	d.offer(offer("B2"))

	assert.Eventually(t, func() bool { return len(rec.declinedIDs()) == 1 }, time.Second, 10*time.Millisecond)
	assert.Equal(t, []string{"B2"}, rec.declinedIDs())
	assert.Equal(t, []string{wa.CallRinging, wa.CallMissed}, rec.states(), "the busy call must not ring the browsers")
	assert.Equal(t, models.CallStatusMissed, history(t, d)["B2"], "a busy caller still needs calling back")
}

func TestCustomerHangingUpWhileRingingIsMissed(t *testing.T) {
	d, rec, _ := newDesk(t)
	d.offer(offer("A1"))
	d.event(call("A1", signaling.TerminateAction{CallRef: signaling.CallRef{CallID: "A1"}}))

	assert.Equal(t, []string{wa.CallRinging, wa.CallMissed}, rec.states())
	assert.Empty(t, rec.declinedIDs(), "the customer already ended it")
	assert.Equal(t, models.CallStatusMissed, history(t, d)["A1"])
	// The line is free again.
	d.offer(offer("C3"))
	assert.Equal(t, wa.CallRinging, rec.events[2].CallState)
}

func TestRingOutDeclinesAndIsMissed(t *testing.T) {
	d, rec, _ := newDesk(t)
	d.offer(offer("A1"))
	d.ringOut("A1")
	d.ringOut("A1")

	assert.Equal(t, []string{"A1"}, rec.declinedIDs(), "declined once even if the timer races a second time")
	assert.Equal(t, []string{wa.CallRinging, wa.CallMissed}, rec.states())
	assert.Equal(t, models.CallStatusMissed, history(t, d)["A1"])
}

func TestRejectOnlyTheRingingCall(t *testing.T) {
	d, rec, _ := newDesk(t)
	d.offer(offer("A1"))
	d.Reject("stale")
	d.Reject("A1")

	assert.Equal(t, []string{"A1"}, rec.declinedIDs())
	assert.Equal(t, []string{wa.CallRinging, wa.CallEnded}, rec.states())
	assert.Equal(t, models.CallStatusRejected, history(t, d)["A1"])
}

func TestDialToABadNumberEndsAtOnceAndFreesTheLine(t *testing.T) {
	d, rec, _ := newDesk(t)
	d.Dial("D1", "not-a-number", nil, "Rina")

	assert.Equal(t, []string{wa.CallEnded}, rec.states())
	assert.True(t, d.reserve("D2"), "the line must not stay held")
}

func TestFrameRoundTrip(t *testing.T) {
	require.Equal(t, voip.WAFrameSamples*2, wa.CallFrameBytes, "the wire frame must match the library's")
	in := make([]int16, voip.WAFrameSamples)
	in[0], in[1], in[len(in)-1] = -32768, 32767, -1

	out, ok := decodeFrame(encodeFrame(in))
	require.True(t, ok)
	assert.Equal(t, in, out)

	_, ok = decodeFrame(make([]byte, wa.CallFrameBytes-2))
	assert.False(t, ok)
}
