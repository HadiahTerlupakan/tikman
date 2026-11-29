package acs

import (
	"strings"

	"github.com/google/uuid"
	"github.com/tikman/olt-provisioning/internal/models"
	"gorm.io/gorm"
)

// SaveValuesPruned stores a GetParameterValues answer to names and, for each
// partial path among them, drops the stored rows under it that the answer
// left out: they no longer exist on the CPE, like a LAN host that left.
// Object rows (ending in ".") are kept, since a GetParameterValues never
// reports them and their absence says nothing.
func (s *Store) SaveValuesPruned(deviceID uuid.UUID, names []string, ps []ParamValue) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if err := (&Store{DB: tx, Key: s.Key}).SaveValues(deviceID, ps); err != nil {
			return err
		}
		reported := make(map[string]bool, len(ps))
		for _, p := range ps {
			reported[p.Name] = true
		}
		for _, name := range names {
			if !strings.HasSuffix(name, ".") {
				continue
			}
			if err := pruneSubtree(tx, deviceID, name, reported); err != nil {
				return err
			}
		}
		return nil
	})
}

func pruneSubtree(tx *gorm.DB, deviceID uuid.UUID, prefix string, reported map[string]bool) error {
	var stored []string
	if err := tx.Model(&models.ACSParameter{}).
		Where(`device_id = ? AND path LIKE ? ESCAPE '\'`, deviceID, likeEscaper.Replace(prefix)+"%").
		Pluck("path", &stored).Error; err != nil {
		return err
	}
	var gone []string
	for _, path := range stored {
		if !reported[path] && !strings.HasSuffix(path, ".") {
			gone = append(gone, path)
		}
	}
	for start := 0; start < len(gone); start += paramBatchSize {
		batch := gone[start:min(start+paramBatchSize, len(gone))]
		if err := tx.Where("device_id = ? AND path IN ?", deviceID, batch).Delete(&models.ACSParameter{}).Error; err != nil {
			return err
		}
	}
	return nil
}
