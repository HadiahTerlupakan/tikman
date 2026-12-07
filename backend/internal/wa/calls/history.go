package calls

import (
	"github.com/google/uuid"
	"github.com/tikman/olt-provisioning/internal/models"
	"github.com/tikman/olt-provisioning/internal/wa"
	"go.uber.org/zap"
)

// The history writes below are logged, never fatal: a database blip must not
// drop a customer's call, it only leaves the call out of the Panggilan tab.

func (d *Desk) record(id string, direction models.CSCallDirection, status models.CSCallStatus,
	who wa.Event, agentID *uuid.UUID, agent string,
) {
	call := &models.CSCall{
		WAAccountID: d.accountID, CallID: id, Direction: direction, Status: status,
		Phone: who.Phone, CustomerName: who.SenderName, AgentID: agentID, AgentName: agent,
	}
	if convID, err := uuid.Parse(who.ConversationID); err == nil {
		call.ConversationID = &convID
	}
	if err := d.history.Start(call); err != nil {
		d.logger.Warn("Could not record a WhatsApp call", zap.String("call_id", id), zap.Error(err))
	}
}

func (d *Desk) answered(id string, agentID *uuid.UUID, agent string) {
	if err := d.history.Answered(id, agentID, agent); err != nil {
		d.logger.Warn("Could not record who answered a call", zap.String("call_id", id), zap.Error(err))
	}
}

func (d *Desk) finish(id string, status models.CSCallStatus) {
	if err := d.history.Finish(id, status); err != nil {
		d.logger.Warn("Could not record how a call ended", zap.String("call_id", id), zap.Error(err))
	}
}
