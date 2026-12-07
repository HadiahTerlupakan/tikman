package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/tikman/olt-provisioning/internal/middleware"
	"github.com/tikman/olt-provisioning/internal/wa"
)

type dialRequest struct {
	AccountID string `json:"account_id" binding:"required,uuid"`
	Phone     string `json:"phone" binding:"required"`
}

// dialNumber turns what a CS typed into the digits WhatsApp dials: a leading
// 0 is an Indonesian number, and spaces, dashes and the plus sign go. ok is
// false for anything that is not a plausible phone number.
func dialNumber(typed string) (string, bool) {
	digits := strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9':
			return r
		case r == ' ' || r == '-' || r == '+' || r == '(' || r == ')':
			return -1
		}
		return 'x'
	}, typed)
	if strings.HasPrefix(digits, "0") {
		digits = "62" + digits[1:]
	}
	if strings.Contains(digits, "x") || len(digits) < 8 || len(digits) > 15 {
		return "", false
	}
	return digits, true
}

// DialCall places a WhatsApp call from a CS number. The call is this CS's from
// the start, so their browser can open the audio while the phone still rings.
func (h *CSHandler) DialCall(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: "unauthenticated", Code: "UNAUTHENTICATED"})
		return
	}
	var req dialRequest
	if c.ShouldBindJSON(&req) != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid call", Code: "INVALID_CALL"})
		return
	}
	phone, ok := dialNumber(req.Phone)
	if !ok {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "invalid phone number", Code: "INVALID_PHONE"})
		return
	}

	callID := strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", ""))
	err := h.redis.SetNX(c.Request.Context(), wa.CallOwnerKey(callID), userID.String(), wa.CallClaimTTL).Err()
	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: err.Error(), Code: "CALL_FAILED"})
		return
	}
	agent := ""
	if user, err := h.users.GetByID(userID); err == nil {
		agent = user.Username
	}
	err = h.publishCallControl(c.Request.Context(), wa.CallControl{
		Action: wa.CallDial, CallID: callID, AccountID: req.AccountID,
		Agent: agent, AgentID: userID.String(), Phone: phone,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: err.Error(), Code: "CALL_FAILED"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"call_id": callID, "phone": phone})
}

// ListCalls answers the call history, newest first, narrowed by ?search=,
// with the labels of the numbers that can take calls.
func (h *CSHandler) ListCalls(c *gin.Context) {
	calls, err := h.calls.List(c.Query("search"), 0)
	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: err.Error(), Code: "CALL_FAILED"})
		return
	}
	labels := []string{}
	for _, label := range strings.Split(h.callAccounts, ",") {
		if label = strings.TrimSpace(label); label != "" {
			labels = append(labels, label)
		}
	}
	c.JSON(http.StatusOK, gin.H{"calls": calls, "call_accounts": labels})
}
