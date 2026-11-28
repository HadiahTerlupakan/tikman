package acs

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, models.AutoMigrate(db))
	return db
}

func addONT(t *testing.T, db *gorm.DB, ontID int, serial string) uuid.UUID {
	t.Helper()
	ont := models.ONT{OLTID: uuid.New(), PortID: 1, ONTID: ontID, SerialNumber: serial}
	require.NoError(t, db.Create(&ont).Error)
	return ont.ID
}

func TestNormalizeSerial(t *testing.T) {
	cases := map[string]string{
		"zteg c1234567":    "ZTEGC1234567",
		"5A544547C1234567": "ZTEGC1234567",
		"48575443abcdef01": "HWTCABCDEF01",
		"C1234567":         "C1234567",
		"1234567890":       "1234567890",
		"0011223344556677": "0011223344556677",
	}
	for in, want := range cases {
		assert.Equal(t, want, NormalizeSerial(in), in)
	}
}

func TestLinkONT(t *testing.T) {
	db := testDB(t)
	zte := addONT(t, db, 1, "ZTEGC1234567")
	addONT(t, db, 2, "HSGQ00000011")
	addONT(t, db, 3, "GGCL00000011")

	got, err := LinkONT(db, "5A544547C1234567")
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, zte, *got)

	got, err = LinkONT(db, "C1234567")
	require.NoError(t, err)
	require.NotNil(t, got, "unique 8-char suffix links")
	assert.Equal(t, zte, *got)

	got, err = LinkONT(db, "00000011")
	require.NoError(t, err)
	assert.Nil(t, got, "ambiguous suffix does not link")

	got, err = LinkONT(db, "NOPE99999999")
	require.NoError(t, err)
	assert.Nil(t, got)

	got, err = LinkONT(db, "")
	require.NoError(t, err)
	assert.Nil(t, got, "empty serial never links")
}
