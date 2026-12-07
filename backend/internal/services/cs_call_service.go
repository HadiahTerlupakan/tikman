package services

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/tikman/olt-provisioning/internal/models"
	"gorm.io/gorm"
)

// maxCallsListed bounds one page of the call history.
const maxCallsListed = 200

// CSCallService keeps the history of WhatsApp voice calls.
type CSCallService struct {
	db *gorm.DB
}

// NewCSCallService constructs a CSCallService.
func NewCSCallService(db *gorm.DB) *CSCallService {
	return &CSCallService{db: db}
}

// Start records a call that has just begun to ring.
func (s *CSCallService) Start(call *models.CSCall) error {
	if call.StartedAt.IsZero() {
		call.StartedAt = time.Now()
	}
	if err := s.db.Create(call).Error; err != nil {
		return fmt.Errorf("record call: %w", err)
	}
	return nil
}

// Answered records who picked the call up, and when.
func (s *CSCallService) Answered(callID string, agentID *uuid.UUID, agentName string) error {
	return s.update(callID, map[string]any{
		"status":      models.CallStatusAnswered,
		"answered_at": time.Now(),
		"agent_id":    agentID,
		"agent_name":  agentName,
	})
}

// Finish records how the call ended.
func (s *CSCallService) Finish(callID string, status models.CSCallStatus) error {
	return s.update(callID, map[string]any{"status": status, "ended_at": time.Now()})
}

func (s *CSCallService) update(callID string, fields map[string]any) error {
	err := s.db.Model(&models.CSCall{}).Where("call_id = ?", callID).Updates(fields).Error
	if err != nil {
		return fmt.Errorf("update call: %w", err)
	}
	return nil
}

// List answers the newest calls first, narrowed to a name or number when
// search is set.
func (s *CSCallService) List(search string, limit int) ([]models.CSCall, error) {
	if limit <= 0 || limit > maxCallsListed {
		limit = maxCallsListed
	}
	query := s.db.Order("started_at DESC").Limit(limit)
	if search = strings.TrimSpace(search); search != "" {
		like := "%" + strings.ToLower(search) + "%"
		query = query.Where("LOWER(customer_name) LIKE ? OR phone LIKE ?", like, like)
	}
	var calls []models.CSCall
	if err := query.Find(&calls).Error; err != nil {
		return nil, fmt.Errorf("list calls: %w", err)
	}
	return calls, nil
}
