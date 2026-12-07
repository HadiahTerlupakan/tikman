package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
	"github.com/tikman/olt-provisioning/internal/services"
	"github.com/tikman/olt-provisioning/internal/wa"
)

// callEnv is a CS handler on a real Redis, because the claim is a SETNX and
// the audio rides pub/sub: a fake would only restate what the test expects.
type callEnv struct {
	*csHandlerEnv
	redis  *redis.Client
	callID string
}

func setupCalls(t *testing.T) *callEnv {
	env := setupCSHandler(t)
	client := acsTestRedis(t)
	env.handler.redis = client
	env.handler.calls = services.NewCSCallService(env.db)
	// A fresh id per test: the claim key outlives the test in a shared Redis.
	callID := strings.ReplaceAll(uuid.NewString(), "-", "")
	t.Cleanup(func() { client.Del(context.Background(), wa.CallOwnerKey(callID)) })
	return &callEnv{csHandlerEnv: env, redis: client, callID: callID}
}

func (e *callEnv) router(user uuid.UUID) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("user_id", user)
		c.Set("user_role", models.UserRoleCS)
		c.Next()
	})
	r.GET("/calls", e.handler.ListCalls)
	r.POST("/calls", e.handler.DialCall)
	r.POST("/calls/:id/answer", e.handler.AnswerCall)
	r.POST("/calls/:id/reject", e.handler.RejectCall)
	r.POST("/calls/:id/hangup", e.handler.HangupCall)
	r.GET("/calls/:id/audio", e.handler.CallAudio)
	return r
}

func (e *callEnv) post(user uuid.UUID, action, callID string) int {
	body := `{"account_id":"` + e.account.ID.String() + `"}`
	req := httptest.NewRequest(http.MethodPost, "/calls/"+callID+"/"+action, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.router(user).ServeHTTP(w, req)
	return w.Code
}

// controls collects what the handler tells the wa process.
func (e *callEnv) controls(t *testing.T) <-chan wa.CallControl {
	sub := e.redis.Subscribe(context.Background(), wa.CallControlChannel)
	_, err := sub.Receive(context.Background())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sub.Close() })
	out := make(chan wa.CallControl, 8)
	go func() {
		for msg := range sub.Channel() {
			var ctl wa.CallControl
			if json.Unmarshal([]byte(msg.Payload), &ctl) == nil && (ctl.CallID == e.callID || ctl.Action == wa.CallDial) {
				out <- ctl
			}
		}
	}()
	return out
}

func next(t *testing.T, ch <-chan wa.CallControl) wa.CallControl {
	select {
	case ctl := <-ch:
		return ctl
	case <-time.After(2 * time.Second):
		t.Fatal("no call control was published")
		return wa.CallControl{}
	}
}

func TestAnswerCall_FirstCSWins(t *testing.T) {
	env := setupCalls(t)
	controls := env.controls(t)

	require.Equal(t, http.StatusNoContent, env.post(env.cs, "answer", env.callID))
	ctl := next(t, controls)
	assert.Equal(t, wa.CallAccept, ctl.Action)
	assert.Equal(t, env.account.ID.String(), ctl.AccountID)
	assert.Equal(t, "Budi Santoso", ctl.Agent, "the other browsers show who answered")

	assert.Equal(t, http.StatusConflict, env.post(env.otherCS, "answer", env.callID))
	assert.Equal(t, http.StatusConflict, env.post(env.otherCS, "reject", env.callID),
		"an answered call can no longer be declined by someone else")
}

func TestRejectCall_WhileRinging(t *testing.T) {
	env := setupCalls(t)
	controls := env.controls(t)

	require.Equal(t, http.StatusNoContent, env.post(env.cs, "reject", env.callID))
	assert.Equal(t, wa.CallReject, next(t, controls).Action)
}

func TestHangupCall_OnlyByWhoAnswered(t *testing.T) {
	env := setupCalls(t)
	controls := env.controls(t)
	require.Equal(t, http.StatusNoContent, env.post(env.cs, "answer", env.callID))
	next(t, controls)

	assert.Equal(t, http.StatusForbidden, env.post(env.otherCS, "hangup", env.callID))
	require.Equal(t, http.StatusNoContent, env.post(env.cs, "hangup", env.callID))
	assert.Equal(t, wa.CallHangup, next(t, controls).Action)
}

func TestCallRoutes_RefuseMalformedIDs(t *testing.T) {
	env := setupCalls(t)
	assert.Equal(t, http.StatusBadRequest, env.post(env.cs, "answer", "bad:id*"))
}

func TestCallAudio_RelaysBothWaysForTheOwnerOnly(t *testing.T) {
	env := setupCalls(t)
	require.Equal(t, http.StatusNoContent, env.post(env.cs, "answer", env.callID))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	other := httptest.NewServer(env.router(env.otherCS))
	defer other.Close()
	_, resp, err := websocket.Dial(ctx, wsURL(other.URL, env.callID), nil)
	require.Error(t, err)
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	up := env.redis.Subscribe(ctx, wa.CallUpChannel(env.callID))
	defer func() { _ = up.Close() }()
	_, err = up.Receive(ctx)
	require.NoError(t, err)

	srv := httptest.NewServer(env.router(env.cs))
	defer srv.Close()
	conn, _, err := websocket.Dial(ctx, wsURL(srv.URL, env.callID), nil)
	require.NoError(t, err)
	defer func() { _ = conn.CloseNow() }()

	mic := make([]byte, wa.CallFrameBytes)
	mic[0] = 7
	require.NoError(t, conn.Write(ctx, websocket.MessageBinary, mic))
	got := <-up.Channel()
	assert.Equal(t, string(mic), got.Payload, "the CS's frame reaches the wa process")

	voice := make([]byte, wa.CallFrameBytes)
	voice[1] = 9
	require.Eventually(t, func() bool {
		n, _ := env.redis.Publish(ctx, wa.CallDownChannel(env.callID), voice).Result()
		return n > 0
	}, 2*time.Second, 20*time.Millisecond, "the api subscribes to the customer's voice")
	_, data, err := conn.Read(ctx)
	require.NoError(t, err)
	assert.Equal(t, voice, data)
}

func wsURL(base, callID string) string {
	return "ws" + strings.TrimPrefix(base, "http") + "/calls/" + callID + "/audio"
}

func TestDialNumberNormalisesIndonesianNumbers(t *testing.T) {
	for typed, want := range map[string]string{
		"0812-3456-789": "628123456789", "+62 812 3456 789": "628123456789", "628123456789": "628123456789",
	} {
		got, ok := dialNumber(typed)
		assert.True(t, ok, typed)
		assert.Equal(t, want, got, typed)
	}
	for _, bad := range []string{"", "12345", "0812abc", "08123456789012345"} {
		_, ok := dialNumber(bad)
		assert.False(t, ok, bad)
	}
}

func TestDialClaimsTheCallForTheCallerAndAsksWaToDial(t *testing.T) {
	env := setupCalls(t)
	controls := env.controls(t)

	body := `{"account_id":"` + env.account.ID.String() + `","phone":"0812 3456 789"}`
	req := httptest.NewRequest(http.MethodPost, "/calls", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	env.router(env.cs).ServeHTTP(w, req)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	var resp struct {
		CallID string `json:"call_id"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	require.Regexp(t, callIDPattern, resp.CallID)
	t.Cleanup(func() { env.redis.Del(context.Background(), wa.CallOwnerKey(resp.CallID)) })

	ctl := <-controls
	assert.Equal(t, wa.CallDial, ctl.Action)
	assert.Equal(t, resp.CallID, ctl.CallID)
	assert.Equal(t, "628123456789", ctl.Phone)
	assert.Equal(t, env.cs.String(), ctl.AgentID)
	// The caller owns it, so only they may hang it up.
	assert.Equal(t, http.StatusForbidden, env.post(env.otherCS, "hangup", resp.CallID))
}

func TestListCallsNewestFirst(t *testing.T) {
	env := setupCalls(t)
	require.NoError(t, env.handler.calls.Start(&models.CSCall{
		WAAccountID: env.account.ID, CallID: "A1", Direction: models.CallIncoming,
		Status: models.CallStatusMissed, Phone: "628111",
	}))
	req := httptest.NewRequest(http.MethodGet, "/calls?search=8111", nil)
	w := httptest.NewRecorder()
	env.router(env.cs).ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"call_id":"A1"`)
	assert.Contains(t, w.Body.String(), `"status":"missed"`)
	assert.Contains(t, w.Body.String(), `"call_accounts":[]`)
}
