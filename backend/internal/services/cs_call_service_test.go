package services

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
)

func TestCSCallService_RecordsACallFromRingToEnd(t *testing.T) {
	db := setupTestDB(t)
	svc := NewCSCallService(db)
	account := uuid.New()

	require.NoError(t, svc.Start(&models.CSCall{
		WAAccountID: account, CallID: "A1", Direction: models.CallIncoming,
		Status: models.CallStatusRinging, Phone: "628111", CustomerName: "Budi",
	}))
	agent := uuid.New()
	require.NoError(t, svc.Answered("A1", &agent, "Rina"))
	require.NoError(t, svc.Finish("A1", models.CallStatusCompleted))

	calls, err := svc.List("", 0)
	require.NoError(t, err)
	require.Len(t, calls, 1)
	got := calls[0]
	assert.Equal(t, models.CallStatusCompleted, got.Status)
	assert.Equal(t, "Rina", got.AgentName)
	assert.Equal(t, agent, *got.AgentID)
	require.NotNil(t, got.AnsweredAt)
	require.NotNil(t, got.EndedAt)
}

func TestCSCallService_ListsNewestFirstAndSearches(t *testing.T) {
	db := setupTestDB(t)
	svc := NewCSCallService(db)
	account := uuid.New()
	base := time.Now().Add(-time.Hour)
	for i, c := range []struct{ id, phone, name string }{
		{"A1", "628111", "Budi Santoso"},
		{"B2", "628222", "Siti"},
		{"C3", "628111", "Budi Santoso"},
	} {
		require.NoError(t, svc.Start(&models.CSCall{
			WAAccountID: account, CallID: c.id, Direction: models.CallIncoming,
			Status: models.CallStatusMissed, Phone: c.phone, CustomerName: c.name,
			StartedAt: base.Add(time.Duration(i) * time.Minute),
		}))
	}

	all, err := svc.List("", 0)
	require.NoError(t, err)
	assert.Equal(t, []string{"C3", "B2", "A1"}, callIDs(all))

	byName, err := svc.List("budi", 0)
	require.NoError(t, err)
	assert.Equal(t, []string{"C3", "A1"}, callIDs(byName))

	byNumber, err := svc.List("8222", 0)
	require.NoError(t, err)
	assert.Equal(t, []string{"B2"}, callIDs(byNumber))
}

func callIDs(calls []models.CSCall) []string {
	out := make([]string, len(calls))
	for i, c := range calls {
		out[i] = c.CallID
	}
	return out
}
