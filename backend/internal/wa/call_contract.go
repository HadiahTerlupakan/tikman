package wa

import "time"

// The voice-call wire between the api, which holds the CS browsers, and the wa
// process, which holds the WhatsApp connection. It stays free of the VoIP
// library on purpose: that library needs cgo and libopus, and the api image is
// built without cgo, so only cmd/wa may import internal/wa/calls.

// CallControlChannel carries a CS's answer, decline or hang-up to the wa
// process.
const CallControlChannel = "cs:call"

// Call control actions carried on CallControlChannel.
const (
	CallAccept = "accept"
	CallReject = "reject"
	CallHangup = "hangup"
	// CallDial places a call to Phone. The api picks its CallID, so the
	// browser that asked can open the audio before WhatsApp answers.
	CallDial = "dial"
)

// Call states announced on EventsChannel as EventCall events.
const (
	CallRinging = "ringing"
	// CallDialing is an outgoing call ringing the customer's phone. Only the
	// CS who placed it is on it; the others just refresh the history.
	CallDialing  = "dialing"
	CallAnswered = "answered"
	CallEnded    = "ended"
	// CallMissed is a call nobody answered: the customer gave up, or it rang
	// out. It is what a CS has to call back.
	CallMissed = "missed"
)

// CallFrameBytes is one 60 ms frame of 16 kHz mono s16le audio, the only
// message either side of the audio bridge sends.
const CallFrameBytes = 960 * 2

// CallClaimTTL bounds how long one CS owns a call. It outlives any real call
// and only matters when the hang-up never arrives, so a stale claim cannot
// block anything for long.
const CallClaimTTL = 4 * time.Hour

// CallControl is one CS action on CallControlChannel.
type CallControl struct {
	Action    string `json:"action"`
	CallID    string `json:"call_id"`
	AccountID string `json:"account_id"`
	// Agent and AgentID name the CS who answered or dialled: the name for the
	// other browsers to show, the id for the call history.
	Agent   string `json:"agent,omitempty"`
	AgentID string `json:"agent_id,omitempty"`
	// Phone is the number a dial calls, digits only with the country code.
	Phone string `json:"phone,omitempty"`
}

// CallUpChannel carries the CS's microphone, frame by frame, to the wa process.
func CallUpChannel(callID string) string { return "cs:call:" + callID + ":up" }

// CallDownChannel carries the customer's voice, frame by frame, to the api.
func CallDownChannel(callID string) string { return "cs:call:" + callID + ":down" }

// CallOwnerKey holds the id of the CS who answered. Setting it is the claim:
// the first SETNX wins and every other browser is turned away.
func CallOwnerKey(callID string) string { return "cs:call:" + callID + ":owner" }
