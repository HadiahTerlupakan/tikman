package acs

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/tikman/olt-provisioning/internal/models"
	"gorm.io/gorm"
)

const (
	// taskTTL is how long a task waits for its device before it expires; an
	// action asked for yesterday is not wanted on an ONT that wakes up today.
	taskTTL         = 24 * time.Hour
	maxTaskAttempts = 3
)

// Enqueue queues a task for a device.
func (s *Store) Enqueue(deviceID uuid.UUID, kind models.ACSTaskKind, payload any) error {
	task := models.ACSTask{DeviceID: deviceID, Kind: kind, Status: models.ACSTaskQueued}
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		task.Payload = raw
	}
	return s.DB.Create(&task).Error
}

// HasQueued reports whether a device already has a queued task of kind.
func (s *Store) HasQueued(deviceID uuid.UUID, kind models.ACSTaskKind) (bool, error) {
	var n int64
	err := s.DB.Model(&models.ACSTask{}).
		Where("device_id = ? AND kind = ? AND status = ?", deviceID, kind, models.ACSTaskQueued).
		Count(&n).Error
	return n > 0, err
}

// NextTask claims the device's oldest queued task, after expiring stale ones,
// leaving out the tasks in skip. nil means nothing is queued.
func (s *Store) NextTask(deviceID uuid.UUID, skip ...uuid.UUID) (*models.ACSTask, error) {
	var claimed *models.ACSTask
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.ACSTask{}).
			Where("device_id = ? AND status = ? AND created_at < ?", deviceID, models.ACSTaskQueued, time.Now().Add(-taskTTL)).
			Update("status", models.ACSTaskExpired).Error; err != nil {
			return err
		}
		var task models.ACSTask
		q := tx.Where("device_id = ? AND status = ?", deviceID, models.ACSTaskQueued)
		if len(skip) > 0 {
			q = q.Where("id NOT IN ?", skip)
		}
		err := q.Order("created_at").First(&task).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		task.Status, task.Attempts = models.ACSTaskSent, task.Attempts+1
		if err := tx.Model(&task).Updates(map[string]any{"status": task.Status, "attempts": task.Attempts}).Error; err != nil {
			return err
		}
		claimed = &task
		return nil
	})
	return claimed, err
}

// FinishTask marks a task done.
func (s *Store) FinishTask(id uuid.UUID) error {
	return s.DB.Model(&models.ACSTask{}).Where("id = ?", id).
		Updates(map[string]any{"status": models.ACSTaskDone, "done_at": time.Now()}).Error
}

// FailTask records a fault. With retry, a task that has attempts left goes
// back to the queue; otherwise it is failed.
func (s *Store) FailTask(id uuid.UUID, code, msg string, retry bool) error {
	var task models.ACSTask
	if err := s.DB.First(&task, "id = ?", id).Error; err != nil {
		return err
	}
	updates := map[string]any{"fault_code": code, "fault_string": msg, "status": models.ACSTaskFailed, "done_at": time.Now()}
	if retry && task.Attempts < maxTaskAttempts {
		updates["status"], updates["done_at"] = models.ACSTaskQueued, nil
	}
	return s.DB.Model(&task).Updates(updates).Error
}

// RequeueSent puts back tasks a stopped acsd had sent but never saw answered.
// An add_object is failed instead: its AddObject may have made an instance,
// and a replay would make a second.
func (s *Store) RequeueSent() (int64, error) {
	var n int64
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.ACSTask{}).
			Where("status = ? AND kind = ?", models.ACSTaskSent, models.ACSTaskAddObject).
			Updates(map[string]any{"status": models.ACSTaskFailed, "fault_string": addUnanswered + " (acsd restarted)", "done_at": time.Now()}).Error; err != nil {
			return err
		}
		res := tx.Model(&models.ACSTask{}).Where("status = ?", models.ACSTaskSent).Update("status", models.ACSTaskQueued)
		n = res.RowsAffected
		return res.Error
	})
	return n, err
}

// CancelQueued expires a device's queued tasks of kind, once they are moot.
func (s *Store) CancelQueued(deviceID uuid.UUID, kind models.ACSTaskKind) error {
	return s.DB.Model(&models.ACSTask{}).
		Where("device_id = ? AND kind = ? AND status = ?", deviceID, kind, models.ACSTaskQueued).
		Update("status", models.ACSTaskExpired).Error
}
