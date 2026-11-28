package api

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/acs"
)

func acsTestRedis(t *testing.T) *redis.Client {
	t.Helper()
	addr := os.Getenv("TEST_REDIS_ADDR")
	if addr == "" {
		addr = "localhost:6379"
	}
	client := redis.NewClient(&redis.Options{Addr: addr, Password: os.Getenv("REDIS_PASSWORD")})
	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Skip("Redis not available, skipping test")
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// Publish succeeds with nobody listening, so a stopped acsd would otherwise
// read as "ONT dipanggil" while no Connection Request is ever sent.
func TestACSWake_NoListenerIsAnError(t *testing.T) {
	client := acsTestRedis(t)
	assert.ErrorIs(t, acsWake(client)(context.Background(), uuid.New()), errACSNotListening)
}

func TestACSWake_ReachesAcsd(t *testing.T) {
	client := acsTestRedis(t)
	sub := client.Subscribe(context.Background(), acs.WakeChannel)
	t.Cleanup(func() { _ = sub.Close() })
	_, err := sub.Receive(context.Background())
	require.NoError(t, err)

	id := uuid.New()
	require.NoError(t, acsWake(client)(context.Background(), id))
	select {
	case msg := <-sub.Channel():
		assert.Equal(t, id.String(), msg.Payload)
	case <-time.After(2 * time.Second):
		t.Fatal("wake never arrived")
	}
}
