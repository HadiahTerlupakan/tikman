package acs

import (
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/tikman/olt-provisioning/internal/models"
)

// session is one CWMP session: an Inform and the RPCs that follow it.
//
// shortcut: sessions live in this process's memory, so acsd runs as a single
// instance; move them to a Postgres advisory lock before scaling acsd out.
type session struct {
	id       string
	conn     string
	ip       string
	deviceID uuid.UUID
	ns       string
	// handling serialises the requests of one session: a CPE that posts twice
	// at once must not have both answers applied to the same RPC.
	handling sync.Mutex

	mu       sync.Mutex
	lastSeen time.Time
	lastID   int
	rpcCount int
	task     *models.ACSTask
	rpcs     []any
	step     int
	// retried are tasks that failed in this session and wait for the next
	// one, so one session cannot spend every attempt of a task.
	retried []uuid.UUID
}

func (sess *session) touch() {
	sess.mu.Lock()
	sess.lastSeen = time.Now()
	sess.mu.Unlock()
}

func (sess *session) idle(now time.Time) bool {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	return now.Sub(sess.lastSeen) > sessionIdle
}

func (s *Server) open(deviceID uuid.UUID, conn, ns string) *session {
	sess := &session{id: randomHex(16), conn: conn, ip: hostOf(conn), deviceID: deviceID, ns: ns, lastSeen: time.Now()}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byID == nil {
		s.byID, s.byConn, s.byDevice = map[string]*session{}, map[string]*session{}, map[uuid.UUID]*session{}
	}
	s.byID[sess.id], s.byConn[conn], s.byDevice[deviceID] = sess, sess, sess
	return sess
}

// lookup finds the session of a request: by cookie, from the address that
// authenticated it, or for a CPE that keeps no cookies, by its TCP
// connection. An idle session is ended, not resumed.
func (s *Server) lookup(r *http.Request) *session {
	s.mu.Lock()
	var sess *session
	if c, err := r.Cookie(sessionCookie); err == nil {
		if byCookie := s.byID[c.Value]; byCookie != nil && byCookie.ip == remoteIP(r) {
			sess = byCookie
		}
	}
	if sess == nil {
		sess = s.byConn[r.RemoteAddr]
	}
	s.mu.Unlock()
	if sess != nil && sess.idle(time.Now()) {
		s.end(sess)
		return nil
	}
	return sess
}

// end drops a session; a task it had sent goes back to the queue.
func (s *Server) end(sess *session) {
	s.mu.Lock()
	if s.byID[sess.id] == sess {
		delete(s.byID, sess.id)
	}
	if s.byConn[sess.conn] == sess {
		delete(s.byConn, sess.conn)
	}
	if s.byDevice[sess.deviceID] == sess {
		delete(s.byDevice, sess.deviceID)
	}
	s.mu.Unlock()
	if task := sess.takeTask(); task != nil {
		s.failTask(sess, task, "", "session ended before the CPE answered", true)
	}
}

// Sweep ends sessions idle since before now-sessionIdle.
func (s *Server) Sweep(now time.Time) {
	s.mu.Lock()
	var stale []*session
	for _, sess := range s.byID {
		if sess.idle(now) {
			stale = append(stale, sess)
		}
	}
	s.mu.Unlock()
	for _, sess := range stale {
		s.end(sess)
	}
}

func (sess *session) takeTask() *models.ACSTask {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	task := sess.task
	sess.task, sess.rpcs, sess.step = nil, nil, 0
	return task
}
