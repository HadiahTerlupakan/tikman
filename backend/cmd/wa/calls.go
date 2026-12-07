package main

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/tikman/olt-provisioning/internal/wa"
	"go.uber.org/zap"
)

// callsEnabled answers whether the number labelled label is listed in
// WA_CALL_ACCOUNTS.
func callsEnabled(list, label string) bool {
	for _, name := range strings.Split(list, ",") {
		if name = strings.TrimSpace(name); name != "" && strings.EqualFold(name, label) {
			return true
		}
	}
	return false
}

// callLoop applies CS answers, declines and hang-ups to the number whose call
// they name.
func callLoop(ctx context.Context, redisClient *redis.Client, live *sessions, logger *zap.Logger) {
	sub := redisClient.Subscribe(ctx, wa.CallControlChannel)
	defer func() { _ = sub.Close() }()

	messages := sub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, open := <-messages:
			if !open {
				return
			}
			applyCall(msg.Payload, live, logger)
		}
	}
}

// applyCall acts on one call control message. Each action is a round trip to
// WhatsApp, so it runs off this loop: one slow answer must not hold up a
// hang-up on another number.
func applyCall(payload string, live *sessions, logger *zap.Logger) {
	var msg wa.CallControl
	if err := json.Unmarshal([]byte(payload), &msg); err != nil {
		logger.Warn("Could not decode a call control message", zap.Error(err))
		return
	}
	accountID, err := uuid.Parse(msg.AccountID)
	if err != nil {
		return
	}
	desk := live.desk(accountID)
	if desk == nil {
		return
	}

	var agentID *uuid.UUID
	if id, err := uuid.Parse(msg.AgentID); err == nil {
		agentID = &id
	}
	switch msg.Action {
	case wa.CallAccept:
		go desk.Accept(msg.CallID, agentID, msg.Agent)
	case wa.CallDial:
		go desk.Dial(msg.CallID, msg.Phone, agentID, msg.Agent)
	case wa.CallReject:
		go desk.Reject(msg.CallID)
	case wa.CallHangup:
		go desk.Hangup(msg.CallID)
	default:
		logger.Warn("Unknown call control action", zap.String("action", msg.Action))
	}
}
