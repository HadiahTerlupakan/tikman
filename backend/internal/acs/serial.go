package acs

import (
	"encoding/hex"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/tikman/olt-provisioning/internal/models"
	"gorm.io/gorm"
)

const (
	// hexSerialLen is a GPON serial written all in hex: 4 vendor bytes, 4 more.
	hexSerialLen = 16
	// serialSuffixLen is the vendor-specific part of a GPON serial, which some
	// CPEs report on its own.
	serialSuffixLen = 8
)

// NormalizeSerial brings a GPON serial to the form the OLT shows: four vendor
// letters and eight hex digits, upper case. A form it does not recognise is
// returned upper-cased and without spaces.
func NormalizeSerial(s string) string {
	s = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(s), " ", ""))
	if len(s) != hexSerialLen {
		return s
	}
	vendor, err := hex.DecodeString(s[:8])
	if err != nil || !allLetters(vendor) {
		return s
	}
	return string(vendor) + s[8:]
}

func allLetters(b []byte) bool {
	for _, c := range b {
		if c < 'A' || c > 'Z' {
			return false
		}
	}
	return true
}

func alnum(s string) bool {
	for _, c := range s {
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// ExactONT finds the ONT whose serial is exactly this one, once normalised.
// nil means none.
func ExactONT(db *gorm.DB, serial string) (*uuid.UUID, error) {
	serial = NormalizeSerial(serial)
	if serial == "" || !alnum(serial) {
		return nil, nil
	}
	var ont models.ONT
	err := db.Select("id").Where("UPPER(serial_number) = ?", serial).First(&ont).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ont.ID, nil
}

// LinkONT finds the ONT a CPE serial belongs to. A bare 8-character serial
// links only when exactly one ONT ends with it. nil means no unique match.
func LinkONT(db *gorm.DB, serial string) (*uuid.UUID, error) {
	if id, err := ExactONT(db, serial); id != nil || err != nil {
		return id, err
	}
	serial = NormalizeSerial(serial)
	if len(serial) != serialSuffixLen || !alnum(serial) {
		return nil, nil
	}
	var ids []uuid.UUID
	if err := db.Model(&models.ONT{}).Where("UPPER(serial_number) LIKE ?", "%"+serial).Limit(2).Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	if len(ids) != 1 {
		return nil, nil
	}
	return &ids[0], nil
}
