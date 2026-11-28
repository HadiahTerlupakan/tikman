package acs

import (
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/tikman/olt-provisioning/internal/models"
	"go.uber.org/zap"
)

const (
	maxBody     = 4 << 20
	sessionIdle = 60 * time.Second
	maxRPCs     = 200
	// busyRetryAfter is what a CPE is told when its previous session is still
	// open; CWMP CPEs back off and inform again.
	busyRetryAfter = "30"
	sessionCookie  = "acs_session"
)

// AuthResult is the outcome of authenticating an Inform.
type AuthResult int

// The authentication outcomes. AuthDenied is a wrong credential and counts
// towards the address's ban; AuthRefused is a right credential that policy
// turns away (quarantine, disabled), which must not ban a NAT many CPEs share.
const (
	AuthOK AuthResult = iota
	AuthChallenge
	AuthDenied
	AuthRefused
)

// Authenticator decides whether an Inform may open a session.
type Authenticator interface {
	Authenticate(r *http.Request, in *Inform) AuthResult
}

// Server is the CWMP endpoint CPEs inform to.
type Server struct {
	Store   *Store
	Digest  *DigestServer
	Limiter *AuthLimiter
	Auth    Authenticator
	Logger  *zap.Logger
	// OnInform, when set, queues what a device needs after each Inform.
	OnInform func(*Store, *models.ACSDevice, *Inform) error

	mu       sync.Mutex
	byID     map[string]*session
	byConn   map[string]*session
	byDevice map[uuid.UUID]*session
}

// ServeHTTP handles one CWMP POST.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	ip := remoteIP(r)
	env, status := readEnvelope(w, r)
	if status != http.StatusOK {
		w.WriteHeader(status)
		return
	}
	if env != nil {
		if in, ok := env.Body.(*Inform); ok {
			s.handleInform(w, r, env, in, ip)
			return
		}
	}
	sess := s.lookup(r)
	if sess == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.continueSession(w, sess, env)
}

func readEnvelope(w http.ResponseWriter, r *http.Request) (*Envelope, int) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return nil, http.StatusRequestEntityTooLarge
	}
	if err != nil {
		return nil, http.StatusBadRequest
	}
	env, err := Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, http.StatusBadRequest
	}
	return env, http.StatusOK
}

func (s *Server) handleInform(w http.ResponseWriter, r *http.Request, env *Envelope, in *Inform, ip string) {
	// Only new sessions are refused: a ban must not cut off sessions that
	// authenticated before it, from other CPEs behind the same NAT.
	if s.Limiter.Blocked(ip) {
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	switch s.Auth.Authenticate(r, in) {
	case AuthChallenge:
		s.Digest.Challenge(w)
		return
	case AuthDenied:
		s.Limiter.Fail(ip)
		w.WriteHeader(http.StatusUnauthorized)
		return
	case AuthRefused:
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if s.deviceBusy(DeviceKey(in.DeviceID), r.RemoteAddr) {
		w.Header().Set("Retry-After", busyRetryAfter)
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	d, _, err := s.Store.UpsertFromInform(in, ip)
	if err != nil {
		s.Logger.Error("Storing inform", zap.String("device", DeviceKey(in.DeviceID)), zap.Error(err))
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if s.OnInform != nil {
		if err := s.OnInform(s.Store, d, in); err != nil {
			s.Logger.Error("Queueing provisioning", zap.String("device", d.DeviceKey), zap.Error(err))
		}
	}
	sess := s.open(d.ID, r.RemoteAddr, env.NS)
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: sess.id, HttpOnly: true, Path: "/"})
	s.reply(w, sess, env.ID, &InformResponse{})
}

// deviceBusy reports whether another live session holds the device. A CPE
// informing again on the connection of its own session restarts it.
func (s *Server) deviceBusy(key, conn string) bool {
	d, err := s.Store.DeviceByKey(key)
	if err != nil {
		return false
	}
	s.mu.Lock()
	sess := s.byDevice[d.ID]
	s.mu.Unlock()
	if sess == nil {
		return false
	}
	if sess.conn == conn || sess.idle(time.Now()) {
		s.end(sess)
		return false
	}
	return true
}

func (s *Server) continueSession(w http.ResponseWriter, sess *session, env *Envelope) {
	sess.handling.Lock()
	defer sess.handling.Unlock()
	sess.touch()
	if env != nil {
		switch env.Body.(type) {
		case *GetRPCMethods:
			s.reply(w, sess, env.ID, &GetRPCMethodsResponse{})
			return
		case *TransferComplete:
			s.reply(w, sess, env.ID, &TransferCompleteResponse{})
			return
		}
		s.handleResponse(sess, env.Body)
	}
	s.sendNext(w, sess)
}

func (s *Server) reply(w http.ResponseWriter, sess *session, id string, body any) {
	w.Header().Set("Content-Type", `text/xml; charset="utf-8"`)
	if err := Encode(w, &Envelope{NS: sess.ns, ID: id, Body: body}); err != nil {
		s.Logger.Error("Encoding reply", zap.Error(err))
	}
}

func (s *Server) finish(w http.ResponseWriter, sess *session) {
	s.end(sess)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) nextID(sess *session) string {
	sess.lastID++
	return strconv.Itoa(sess.lastID)
}

func remoteIP(r *http.Request) string { return hostOf(r.RemoteAddr) }

func hostOf(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return host
}
