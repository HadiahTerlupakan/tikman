package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"

	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/tikman/olt-provisioning/internal/middleware"
	"github.com/tikman/olt-provisioning/internal/wa"
	"go.uber.org/zap"
)

// callIDPattern is what a WhatsApp call id looks like. The id ends up in Redis
// channel names, so anything else is refused outright.
var callIDPattern = regexp.MustCompile(`^[A-Za-z0-9]{1,64}$`)

type callRequest struct {
	AccountID string `json:"account_id" binding:"required,uuid"`
}

// AnswerCall claims a ringing call for this CS. The first claim wins; every
// other browser gets 409 and stops ringing on the answered event.
func (h *CSHandler) AnswerCall(c *gin.Context) {
	userID, callID, req, ok := h.callInput(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	claimed, err := h.redis.SetNX(ctx, wa.CallOwnerKey(callID), userID.String(), wa.CallClaimTTL).Result()
	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: err.Error(), Code: "CALL_FAILED"})
		return
	}
	if !claimed {
		c.JSON(http.StatusConflict, ErrorResponse{Error: "call already answered", Code: "CALL_TAKEN"})
		return
	}

	agent := ""
	if user, err := h.users.GetByID(userID); err == nil {
		agent = user.Username
	}
	h.sendCallControl(c, wa.CallControl{
		Action: wa.CallAccept, CallID: callID, AccountID: req.AccountID, Agent: agent, AgentID: userID.String(),
	})
}

// RejectCall declines a call nobody has answered.
func (h *CSHandler) RejectCall(c *gin.Context) {
	_, callID, req, ok := h.callInput(c)
	if !ok {
		return
	}
	taken, err := h.redis.Exists(c.Request.Context(), wa.CallOwnerKey(callID)).Result()
	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: err.Error(), Code: "CALL_FAILED"})
		return
	}
	if taken > 0 {
		c.JSON(http.StatusConflict, ErrorResponse{Error: "call already answered", Code: "CALL_TAKEN"})
		return
	}
	h.sendCallControl(c, wa.CallControl{Action: wa.CallReject, CallID: callID, AccountID: req.AccountID})
}

// HangupCall ends a call this CS answered.
func (h *CSHandler) HangupCall(c *gin.Context) {
	userID, callID, req, ok := h.callInput(c)
	if !ok || !h.ownsCall(c, userID, callID) {
		return
	}
	h.sendCallControl(c, wa.CallControl{Action: wa.CallHangup, CallID: callID, AccountID: req.AccountID})
}

// CallAudio carries one answered call's audio between the CS's browser and the
// wa process: binary WebSocket frames one way, Redis pub/sub the other. Only
// the CS who answered may open it.
func (h *CSHandler) CallAudio(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	callID := c.Param("id")
	if !ok || !callIDPattern.MatchString(callID) {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid call", Code: "INVALID_CALL"})
		return
	}
	if !h.ownsCall(c, userID, callID) {
		return
	}

	// Same-origin only (the library's default): the session cookie rides along
	// on a WebSocket handshake, so a foreign page must not be able to open one.
	conn, err := websocket.Accept(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(wa.CallFrameBytes)

	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	sub := h.redis.Subscribe(ctx, wa.CallDownChannel(callID))
	defer func() { _ = sub.Close() }()

	go func() {
		defer cancel()
		for msg := range sub.Channel() {
			if conn.Write(ctx, websocket.MessageBinary, []byte(msg.Payload)) != nil {
				return
			}
		}
	}()
	h.relayMicrophone(ctx, conn, callID)
}

// relayMicrophone forwards the CS's frames until the browser goes away.
func (h *CSHandler) relayMicrophone(ctx context.Context, conn *websocket.Conn, callID string) {
	channel := wa.CallUpChannel(callID)
	for {
		kind, frame, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if kind != websocket.MessageBinary || len(frame) != wa.CallFrameBytes {
			continue
		}
		if err := h.redis.Publish(ctx, channel, frame).Err(); err != nil {
			h.logger.Warn("Could not relay call audio", zap.Error(err))
		}
	}
}

func (h *CSHandler) callInput(c *gin.Context) (uuid.UUID, string, callRequest, bool) {
	var req callRequest
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthenticated", Code: "UNAUTHENTICATED"})
		return uuid.Nil, "", req, false
	}
	callID := c.Param("id")
	if !callIDPattern.MatchString(callID) || c.ShouldBindJSON(&req) != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid call", Code: "INVALID_CALL"})
		return uuid.Nil, "", req, false
	}
	return userID, callID, req, true
}

// ownsCall answers whether this CS answered the call, writing the refusal
// when they did not.
func (h *CSHandler) ownsCall(c *gin.Context, userID uuid.UUID, callID string) bool {
	owner, err := h.redis.Get(c.Request.Context(), wa.CallOwnerKey(callID)).Result()
	if err != nil && !errors.Is(err, redis.Nil) {
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: err.Error(), Code: "CALL_FAILED"})
		return false
	}
	if owner != userID.String() {
		c.JSON(http.StatusForbidden, ErrorResponse{Error: "not your call", Code: "CALL_NOT_YOURS"})
		return false
	}
	return true
}

func (h *CSHandler) sendCallControl(c *gin.Context, msg wa.CallControl) {
	if err := h.publishCallControl(c.Request.Context(), msg); err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: err.Error(), Code: "CALL_FAILED"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *CSHandler) publishCallControl(ctx context.Context, msg wa.CallControl) error {
	payload, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	return h.redis.Publish(ctx, wa.CallControlChannel, payload).Err()
}
