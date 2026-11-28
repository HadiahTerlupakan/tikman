package acs

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// nonceTTL is how long an issued nonce stays valid. A CPE answers a challenge
// within seconds; five minutes leaves room for a slow one and little for replay.
const nonceTTL = 5 * time.Minute

// maxNonces bounds the nonce table: anyone who reaches the port can ask for
// challenges, and memory must not grow with them.
const maxNonces = 10000

const digestScheme = "digest "

// DigestCreds is a parsed Digest Authorization header.
type DigestCreds struct {
	Username, Realm, Nonce, URI, Response, QOP, NC, CNonce string
}

// DigestServer issues and checks HTTP Digest (RFC 2617, MD5) challenges.
type DigestServer struct {
	realm  string
	mu     sync.Mutex
	nonces map[string]*nonceState
	now    func() time.Time
}

// nonceState is when a nonce was issued and the highest nonce count accepted
// with it, so a captured header cannot be replayed.
type nonceState struct {
	issued time.Time
	lastNC uint64
}

// NewDigestServer returns a DigestServer for realm.
func NewDigestServer(realm string) *DigestServer {
	return &DigestServer{realm: realm, nonces: map[string]*nonceState{}, now: time.Now}
}

// Challenge answers 401 with a fresh nonce.
func (d *DigestServer) Challenge(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Digest realm="%s", qop="auth", nonce="%s", algorithm=MD5`, d.realm, d.issue()))
	w.WriteHeader(http.StatusUnauthorized)
}

func (d *DigestServer) issue() string {
	nonce := randomHex(16)
	d.mu.Lock()
	defer d.mu.Unlock()
	now := d.now()
	if len(d.nonces) >= maxNonces {
		d.evict(now)
	}
	d.nonces[nonce] = &nonceState{issued: now}
	return nonce
}

// evict drops expired nonces, and the oldest one if none had expired.
func (d *DigestServer) evict(now time.Time) {
	oldest, oldestAt := "", now
	for n, st := range d.nonces {
		if now.Sub(st.issued) > nonceTTL {
			delete(d.nonces, n)
			continue
		}
		if st.issued.Before(oldestAt) || oldest == "" {
			oldest, oldestAt = n, st.issued
		}
	}
	if len(d.nonces) >= maxNonces {
		delete(d.nonces, oldest)
	}
}

// Known reports whether nonce was issued here and has not expired; an answer
// to anything else deserves a fresh challenge rather than a refusal.
func (d *DigestServer) Known(nonce string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	st, ok := d.nonces[nonce]
	return ok && d.now().Sub(st.issued) <= nonceTTL
}

// DigestResult is the outcome of checking a Digest answer.
type DigestResult int

// The digest outcomes. DigestStale is a right answer to a nonce, or nonce
// count, already spent: the client deserves a fresh challenge.
const (
	DigestBad DigestResult = iota
	DigestOK
	DigestStale
)

// Check checks c, with password, for a request to uri, against a nonce this
// server issued and that has not expired. Each nonce count is accepted once;
// without qop the nonce itself is single-use.
func (d *DigestServer) Check(c DigestCreds, method, uri, password string) DigestResult {
	if c.Realm != d.realm || !sameURI(c.URI, uri) {
		return DigestBad
	}
	want := digestResponse(c, method, password)
	if subtle.ConstantTimeCompare([]byte(want), []byte(strings.ToLower(c.Response))) != 1 {
		return DigestBad
	}
	if !d.consume(c) {
		return DigestStale
	}
	return DigestOK
}

// Verify reports whether Check accepts c.
func (d *DigestServer) Verify(c DigestCreds, method, uri, password string) bool {
	return d.Check(c, method, uri, password) == DigestOK
}

// sameURI accepts the digest uri as the request URI, or as an absolute URL
// whose path is the request URI, which some CPE stacks send.
func sameURI(digestURI, requestURI string) bool {
	if digestURI == requestURI {
		return true
	}
	u, err := url.Parse(digestURI)
	return err == nil && u.IsAbs() && u.RequestURI() == requestURI
}

func (d *DigestServer) consume(c DigestCreds) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	st, ok := d.nonces[c.Nonce]
	if !ok || d.now().Sub(st.issued) > nonceTTL {
		return false
	}
	if c.QOP == "" {
		delete(d.nonces, c.Nonce)
		return true
	}
	nc, err := strconv.ParseUint(c.NC, 16, 64)
	if err != nil || nc <= st.lastNC {
		return false
	}
	st.lastNC = nc
	return true
}

// digestResponse computes the response for c; qop=auth per RFC 2617, or the
// RFC 2069 form when the client sent no qop.
func digestResponse(c DigestCreds, method, password string) string {
	ha1 := md5Hex(c.Username + ":" + c.Realm + ":" + password)
	ha2 := md5Hex(method + ":" + c.URI)
	if c.QOP == "" {
		return md5Hex(ha1 + ":" + c.Nonce + ":" + ha2)
	}
	return md5Hex(strings.Join([]string{ha1, c.Nonce, c.NC, c.CNonce, c.QOP, ha2}, ":"))
}

// ParseDigest reads a Digest Authorization header.
func ParseDigest(h string) (DigestCreds, bool) {
	if len(h) < len(digestScheme) || !strings.EqualFold(h[:len(digestScheme)], digestScheme) {
		return DigestCreds{}, false
	}
	p := parseAuthParams(h[len(digestScheme):])
	return DigestCreds{
		Username: p["username"], Realm: p["realm"], Nonce: p["nonce"], URI: p["uri"],
		Response: p["response"], QOP: p["qop"], NC: p["nc"], CNonce: p["cnonce"],
	}, true
}

// parseAuthParams splits key=value pairs separated by commas, where a value
// may be quoted and contain commas.
func parseAuthParams(s string) map[string]string {
	out := map[string]string{}
	for s = strings.TrimSpace(s); s != ""; s = strings.TrimLeft(s, ", ") {
		eq := strings.IndexByte(s, '=')
		if eq < 0 {
			break
		}
		key := strings.ToLower(strings.TrimSpace(s[:eq]))
		value, rest := readAuthValue(s[eq+1:])
		out[key] = value
		s = rest
	}
	return out
}

func readAuthValue(s string) (value, rest string) {
	s = strings.TrimLeft(s, " ")
	if strings.HasPrefix(s, `"`) {
		end := strings.IndexByte(s[1:], '"')
		if end < 0 {
			return s[1:], ""
		}
		return s[1 : end+1], s[end+2:]
	}
	if comma := strings.IndexByte(s, ','); comma >= 0 {
		return strings.TrimSpace(s[:comma]), s[comma:]
	}
	return strings.TrimSpace(s), ""
}

func md5Hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported platforms
	}
	return hex.EncodeToString(b)
}
