package acs

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
)

// countingCPE answers Connection Requests with Digest and counts every request.
func countingCPE(t *testing.T, user, pass string) (*httptest.Server, *int32) {
	t.Helper()
	d := NewDigestServer("cpe")
	var hits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		c, ok := ParseDigest(r.Header.Get("Authorization"))
		if !ok || c.Username != user || !d.Verify(c, r.Method, r.URL.RequestURI(), pass) {
			d.Challenge(w)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func wakeDevice(t *testing.T, s *Store, crURL string, state models.ACSDeviceState) *models.ACSDevice {
	t.Helper()
	d, _, err := s.UpsertFromInform(hsgqInform(), "127.0.0.1")
	require.NoError(t, err)
	require.NoError(t, s.SetCredentials(d.ID, "acs-x", "p", "cr-x", "crpass"))
	require.NoError(t, s.DB.Model(d).Updates(map[string]any{"cr_url": crURL, "state": state}).Error)
	return d
}

func connReq(t *testing.T, s *Store, cidrs ...string) *ConnReq {
	t.Helper()
	allowed, err := ParseCIDRs(cidrs)
	require.NoError(t, err)
	return NewConnReq(s, allowed)
}

func TestWake_Success(t *testing.T) {
	s := testStore(t)
	srv, hits := countingCPE(t, "cr-x", "crpass")
	d := wakeDevice(t, s, srv.URL+"/cr", models.ACSStateActive)
	require.NoError(t, connReq(t, s, "127.0.0.0/8").Wake(context.Background(), d.ID))
	assert.EqualValues(t, 2, atomic.LoadInt32(hits), "challenge, then the authenticated request")
}

func TestWake_WrongCredentialsIsAnError(t *testing.T) {
	s := testStore(t)
	srv, _ := countingCPE(t, "cr-x", "other")
	d := wakeDevice(t, s, srv.URL+"/cr", models.ACSStateActive)
	assert.Error(t, connReq(t, s, "127.0.0.0/8").Wake(context.Background(), d.ID))
}

func TestWake_RefusedOutsideCIDR(t *testing.T) {
	s := testStore(t)
	srv, hits := countingCPE(t, "cr-x", "crpass")
	d := wakeDevice(t, s, srv.URL+"/cr", models.ACSStateActive)
	err := connReq(t, s, "10.0.0.0/8").Wake(context.Background(), d.ID)
	assert.True(t, errors.Is(err, ErrCRNotAllowed), "got %v", err)
	assert.Zero(t, atomic.LoadInt32(hits), "nothing is sent")
}

func TestWake_HostnameAndSchemeRefused(t *testing.T) {
	s := testStore(t)
	for _, u := range []string{"http://localhost:1/", "ftp://127.0.0.1/", "http://[::1]:1/", "not a url"} {
		d := wakeDevice(t, s, u, models.ACSStateActive)
		err := connReq(t, s, "127.0.0.0/8").Wake(context.Background(), d.ID)
		assert.True(t, errors.Is(err, ErrCRNotAllowed), "%s: got %v", u, err)
		require.NoError(t, s.DB.Delete(d).Error)
	}
}

func TestWake_RedirectNotFollowed(t *testing.T) {
	s := testStore(t)
	var followed int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { atomic.AddInt32(&followed, 1) }))
	defer target.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer redirector.Close()
	d := wakeDevice(t, s, redirector.URL, models.ACSStateActive)
	assert.Error(t, connReq(t, s, "127.0.0.0/8").Wake(context.Background(), d.ID))
	assert.Zero(t, atomic.LoadInt32(&followed))
}

func TestWake_Quarantined(t *testing.T) {
	s := testStore(t)
	srv, hits := countingCPE(t, "cr-x", "crpass")
	d := wakeDevice(t, s, srv.URL, models.ACSStateQuarantined)
	assert.Error(t, connReq(t, s, "127.0.0.0/8").Wake(context.Background(), d.ID))
	assert.Zero(t, atomic.LoadInt32(hits))
}

func TestParseCIDRs(t *testing.T) {
	nets, err := ParseCIDRs([]string{"10.12.8.0/22", " 192.168.72.0/24"})
	require.NoError(t, err)
	assert.Len(t, nets, 2)
	_, err = ParseCIDRs([]string{"10.0.0.1"})
	assert.True(t, err != nil && strings.Contains(err.Error(), "10.0.0.1"))
}
