package services

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/acs"
	"github.com/tikman/olt-provisioning/internal/models"
	"go.uber.org/zap"
)

// SQLite serialises every write and drops FOR UPDATE, so only Postgres can
// show two reboot clicks arriving together.
func TestConcurrentRebootsQueueOneOnPostgres(t *testing.T) {
	if os.Getenv("TEST_POSTGRES_DSN") == "" {
		t.Skip("set TEST_POSTGRES_DSN to race reboots on Postgres")
	}
	db := setupPostgresTestDB(t)
	wake := func(context.Context, uuid.UUID) error { return nil }
	svc := NewACSDeviceService(db, &acs.Store{DB: db, Key: acsTestKey}, wake, NewAuditService(db, zap.NewNop()), zap.NewNop())
	d := seedACSDevice(t, db, "TEST00000030", time.Minute, models.ACSStateActive)

	const clicks = 16
	// Open every connection first: dialling one per goroutine spreads the
	// clicks out by milliseconds, and they then never overlap.
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxIdleConns(clicks)
	var warm sync.WaitGroup
	for i := 0; i < clicks; i++ {
		warm.Add(1)
		go func() { defer warm.Done(); db.Exec("SELECT pg_sleep(0.05)") }()
	}
	warm.Wait()

	start := make(chan struct{})
	ids := make([]uuid.UUID, clicks)
	var wg sync.WaitGroup
	for i := 0; i < clicks; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			res, err := svc.Act(context.Background(), d.ID, ACSActionReboot, uuid.New())
			if assert.NoError(t, err) {
				ids[i] = res.Task.ID
			}
		}(i)
	}
	close(start)
	wg.Wait()

	tasks := acsTasks(t, db, d.ID)
	require.Len(t, tasks, 1)
	for _, id := range ids {
		assert.Equal(t, tasks[0].ID, id)
	}
}
