package acs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func rfc2617Creds() DigestCreds {
	return DigestCreds{
		Username: "Mufasa", Realm: "testrealm@host.com",
		Nonce: "dcd98b7102dd2f0e8b11d0f600bfb0c093", URI: "/dir/index.html",
		QOP: "auth", NC: "00000001", CNonce: "0a4f113b",
		Response: "6629fae49393a05397450978507c4ef1",
	}
}

func TestDigestRFC2617Vector(t *testing.T) {
	d := NewDigestServer("testrealm@host.com")
	d.nonces["dcd98b7102dd2f0e8b11d0f600bfb0c093"] = &nonceState{issued: time.Now()}
	assert.True(t, d.Verify(rfc2617Creds(), http.MethodGet, "/dir/index.html", "Circle Of Life"))
}

func TestDigestWrongPassword(t *testing.T) {
	d := NewDigestServer("testrealm@host.com")
	d.nonces["dcd98b7102dd2f0e8b11d0f600bfb0c093"] = &nonceState{issued: time.Now()}
	assert.False(t, d.Verify(rfc2617Creds(), http.MethodGet, "/dir/index.html", "circle of life"))
}

func TestDigestUnknownNonce(t *testing.T) {
	d := NewDigestServer("testrealm@host.com")
	assert.False(t, d.Verify(rfc2617Creds(), http.MethodGet, "/dir/index.html", "Circle Of Life"))
}

func TestDigestExpiredNonce(t *testing.T) {
	d := NewDigestServer("testrealm@host.com")
	d.nonces["dcd98b7102dd2f0e8b11d0f600bfb0c093"] = &nonceState{issued: time.Now().Add(-nonceTTL - time.Second)}
	assert.False(t, d.Verify(rfc2617Creds(), http.MethodGet, "/dir/index.html", "Circle Of Life"))
}

func TestDigestOtherRealm(t *testing.T) {
	d := NewDigestServer("acs")
	d.nonces["dcd98b7102dd2f0e8b11d0f600bfb0c093"] = &nonceState{issued: time.Now()}
	assert.False(t, d.Verify(rfc2617Creds(), http.MethodGet, "/dir/index.html", "Circle Of Life"))
}

func TestParseDigest(t *testing.T) {
	h := `Digest username="Mufasa", realm="testrealm@host.com", nonce="dcd98b7102dd2f0e8b11d0f600bfb0c093", uri="/dir/index.html", qop=auth, nc=00000001, cnonce="0a4f113b", response="6629fae49393a05397450978507c4ef1", opaque="5ccc069c403ebaf9f0171e9517f40e41"`
	c, ok := ParseDigest(h)
	require.True(t, ok)
	assert.Equal(t, rfc2617Creds(), c)

	_, ok = ParseDigest("Basic dXNlcjpwYXNz")
	assert.False(t, ok)
	c, ok = ParseDigest(`digest username="a,b", realm="r"`)
	require.True(t, ok, "scheme is case-insensitive")
	assert.Equal(t, "a,b", c.Username, "comma inside quotes")
}

func digestCPE(t *testing.T, user, pass string) (*httptest.Server, *int) {
	t.Helper()
	d := NewDigestServer("cpe")
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := ParseDigest(r.Header.Get("Authorization"))
		if !ok || c.Username != user || !d.Verify(c, r.Method, r.URL.RequestURI(), pass) {
			d.Challenge(w)
			return
		}
		hits++
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func TestDigestGetAgainstServer(t *testing.T) {
	srv, hits := digestCPE(t, "cr-x", "s3cret")
	status, err := DigestGet(context.Background(), srv.Client(), srv.URL+"/cr?x=1", "cr-x", "s3cret")
	require.NoError(t, err)
	assert.Equal(t, http.StatusNoContent, status)
	assert.Equal(t, 1, *hits)

	status, err = DigestGet(context.Background(), srv.Client(), srv.URL+"/cr", "cr-x", "wrong")
	require.NoError(t, err)
	assert.Equal(t, http.StatusUnauthorized, status)
}

func TestDigestGetBasicChallenge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); ok && u == "u" && p == "p" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="cpe"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	status, err := DigestGet(context.Background(), srv.Client(), srv.URL, "u", "p")
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
}

func TestAuthLimiter(t *testing.T) {
	now := time.Now()
	l := NewAuthLimiter(3, time.Minute, 10*time.Minute)
	l.now = func() time.Time { return now }
	l.Fail("10.0.0.1")
	l.Fail("10.0.0.1")
	assert.False(t, l.Blocked("10.0.0.1"))
	l.Fail("10.0.0.1")
	assert.True(t, l.Blocked("10.0.0.1"))
	assert.False(t, l.Blocked("10.0.0.2"))

	now = now.Add(11 * time.Minute)
	assert.False(t, l.Blocked("10.0.0.1"), "ban expires")
}

func TestAuthLimiterWindowResets(t *testing.T) {
	now := time.Now()
	l := NewAuthLimiter(3, time.Minute, 10*time.Minute)
	l.now = func() time.Time { return now }
	l.Fail("ip")
	l.Fail("ip")
	now = now.Add(2 * time.Minute)
	l.Fail("ip")
	assert.False(t, l.Blocked("ip"), "failures outside the window do not add up")
}

func TestDigestReplayRejected(t *testing.T) {
	d := NewDigestServer("testrealm@host.com")
	d.nonces["dcd98b7102dd2f0e8b11d0f600bfb0c093"] = &nonceState{issued: time.Now()}
	require.True(t, d.Verify(rfc2617Creds(), http.MethodGet, "/dir/index.html", "Circle Of Life"))
	assert.False(t, d.Verify(rfc2617Creds(), http.MethodGet, "/dir/index.html", "Circle Of Life"), "same nc twice is a replay")
}

func TestDigestURIMustMatchRequest(t *testing.T) {
	d := NewDigestServer("testrealm@host.com")
	d.nonces["dcd98b7102dd2f0e8b11d0f600bfb0c093"] = &nonceState{issued: time.Now()}
	assert.False(t, d.Verify(rfc2617Creds(), http.MethodGet, "/other", "Circle Of Life"))
}

func TestDigestNoQOPIsSingleUse(t *testing.T) {
	d := NewDigestServer("r")
	d.nonces["n1"] = &nonceState{issued: time.Now()}
	c := DigestCreds{Username: "u", Realm: "r", Nonce: "n1", URI: "/"}
	c.Response = digestResponse(c, http.MethodPost, "p")
	require.True(t, d.Verify(c, http.MethodPost, "/", "p"))
	assert.False(t, d.Verify(c, http.MethodPost, "/", "p"))
}

func TestDigestCheckStaleCount(t *testing.T) {
	d := NewDigestServer("testrealm@host.com")
	d.nonces["dcd98b7102dd2f0e8b11d0f600bfb0c093"] = &nonceState{issued: time.Now()}
	require.Equal(t, DigestOK, d.Check(rfc2617Creds(), http.MethodGet, "/dir/index.html", "Circle Of Life"))
	assert.Equal(t, DigestStale, d.Check(rfc2617Creds(), http.MethodGet, "/dir/index.html", "Circle Of Life"))
	assert.Equal(t, DigestBad, d.Check(rfc2617Creds(), http.MethodGet, "/dir/index.html", "wrong"))
}

func TestDigestAbsoluteURI(t *testing.T) {
	d := NewDigestServer("r")
	d.nonces["n1"] = &nonceState{issued: time.Now()}
	c := DigestCreds{Username: "u", Realm: "r", Nonce: "n1", URI: "http://10.0.0.1:47391/", QOP: "auth", NC: "00000001", CNonce: "x"}
	c.Response = digestResponse(c, http.MethodPost, "p")
	assert.True(t, d.Verify(c, http.MethodPost, "/", "p"))
}

func TestDigestNonceTableIsBounded(t *testing.T) {
	d := NewDigestServer("r")
	for i := 0; i < maxNonces+50; i++ {
		d.issue()
	}
	assert.LessOrEqual(t, len(d.nonces), maxNonces)
}
