package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CSCallDirection says who placed a WhatsApp voice call.
type CSCallDirection string

const (
	CallIncoming CSCallDirection = "in"
	CallOutgoing CSCallDirection = "out"
)

// CSCallStatus is where a voice call stands, or how it ended.
type CSCallStatus string

const (
	CallStatusRinging  CSCallStatus = "ringing"
	CallStatusAnswered CSCallStatus = "answered"
	// CallStatusCompleted is a call that was answered and has ended.
	CallStatusCompleted CSCallStatus = "completed"
	// CallStatusMissed is an incoming call nobody answered, including one
	// declined because the number was already on a call.
	CallStatusMissed CSCallStatus = "missed"
	// CallStatusRejected is an incoming call a CS declined.
	CallStatusRejected CSCallStatus = "rejected"
	// CallStatusUnanswered is an outgoing call the customer did not pick up.
	CallStatusUnanswered CSCallStatus = "unanswered"
	// CallStatusFailed is a call that could not be set up at all.
	CallStatusFailed CSCallStatus = "failed"
)

// CSCall is one WhatsApp voice call on a CS number, in or out. The wa process
// writes it as the call moves; the Panggilan tab reads it.
type CSCall struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey" json:"id"`
	WAAccountID uuid.UUID `gorm:"type:uuid;not null;index" json:"wa_account_id"`
	// CallID is WhatsApp's id for an incoming call and the api's for an
	// outgoing one: the id every browser and Redis channel knows it by.
	CallID    string          `gorm:"type:varchar(64);not null;uniqueIndex" json:"call_id"`
	Direction CSCallDirection `gorm:"type:varchar(8);not null" json:"direction"`
	Status    CSCallStatus    `gorm:"type:varchar(16);not null" json:"status"`
	Phone     string          `gorm:"type:varchar(32);not null;index" json:"phone"`
	// CustomerName is the caller's WhatsApp name, or the thread's for a call
	// placed to a known customer.
	CustomerName   string     `gorm:"type:varchar(255)" json:"customer_name"`
	ConversationID *uuid.UUID `gorm:"type:uuid" json:"conversation_id,omitempty"`
	AgentID        *uuid.UUID `gorm:"type:uuid" json:"agent_id,omitempty"`
	AgentName      string     `gorm:"type:varchar(100)" json:"agent_name"`
	StartedAt      time.Time  `gorm:"not null;index" json:"started_at"`
	AnsweredAt     *time.Time `json:"answered_at,omitempty"`
	EndedAt        *time.Time `json:"ended_at,omitempty"`
}

func (c *CSCall) BeforeCreate(tx *gorm.DB) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	return nil
}
