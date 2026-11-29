package acs

import (
	"errors"
	"strconv"

	"github.com/tikman/olt-provisioning/internal/models"
)

// errNoInstance is an AddObjectResponse that does not say what it made.
var errNoInstance = errors.New("acs: AddObjectResponse carries no instance number")

const (
	// addUnanswered fails an add_object whose AddObject may have made an
	// instance nobody saw; the operator, not a retry, decides what is next.
	addUnanswered = "AddObject terkirim tanpa jawaban; periksa daftar WAN di ONT sebelum menambah lagi"
	// faultInvalidName is the CWMP fault for a path the CPE does not have.
	faultInvalidName = "9005"
)

// followAdd queues, behind the AddObject in flight, the SetParameterValues
// that configures instance n and the GetParameterValues that stores it, so
// the page shows the new object without a refresh.
func (sess *session) followAdd(n int) error {
	if n < 1 {
		return errNoInstance
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	add, ok := sess.rpcs[sess.step].(*AddObject)
	if !ok {
		return nil
	}
	inst := add.Path + strconv.Itoa(n) + "."
	if len(add.params) > 0 {
		ps := make([]ParamValue, len(add.params))
		for i, p := range add.params {
			p.Name = inst + p.Name
			ps[i] = p
		}
		sess.rpcs = append(sess.rpcs, &SetParameterValues{Params: ps, Key: add.Key})
	}
	sess.added = inst
	sess.rpcs = append(sess.rpcs, &GetParameterValues{Names: []string{inst}})
	return nil
}

// rollBack answers a fault to the SetParameterValues that configures a new
// instance by deleting that instance next: a half-configured connection
// left on the CPE could take a VLAN or a port. False means no rollback.
func (sess *session) rollBack(f *Fault) bool {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.added == "" || sess.rollback != nil {
		return false
	}
	set, ok := sess.rpcs[sess.step].(*SetParameterValues)
	if !ok {
		return false
	}
	sess.rpcs = append(sess.rpcs[:sess.step+1:sess.step+1], &DeleteObject{Path: sess.added, Key: set.Key})
	sess.step++
	sess.rollback = f
	return true
}

// finishRollback fails the task with the fault that started its rollback,
// whatever the CPE answered to the DeleteObject. Only a rollback the CPE
// confirmed lets the task retry; otherwise the next try could leave a
// second instance beside the first.
func (s *Server) finishRollback(sess *session, body any) bool {
	sess.mu.Lock()
	f := sess.rollback
	sess.mu.Unlock()
	if f == nil {
		return false
	}
	_, deleted := body.(*DeleteObjectResponse)
	s.failTask(sess, sess.takeTask(), f.Code, f.String, deleted && !noRetryFaults[f.Code])
	return true
}

// handleFault answers a CWMP fault to the RPC in flight.
func (s *Server) handleFault(sess *session, rpc any, f *Fault) {
	switch del := rpc.(type) {
	case *AddObject:
		// The CPE refused the AddObject, so it made nothing and a retry is safe.
		s.failTask(sess, sess.takeTask(), f.Code, f.String, !noRetryFaults[f.Code])
		return
	case *DeleteObject:
		if f.Code == faultInvalidName && sess.taskKind() == models.ACSTaskDeleteObject {
			s.goneAlready(sess, del)
			return
		}
	}
	if !sess.rollBack(f) {
		s.failCurrent(sess, f.Code, f.String, !noRetryFaults[f.Code])
	}
}

// goneAlready finishes a delete whose object the CPE no longer has, as when
// a retried delete follows one whose answer was lost: nothing else would
// ever prune the stored copy, since a refresh only upserts.
func (s *Server) goneAlready(sess *session, del *DeleteObject) {
	if err := s.Store.DeleteSubtree(sess.deviceID, del.Path); err != nil {
		s.failCurrent(sess, "", err.Error(), true)
		return
	}
	s.advance(sess)
}

// failCurrent fails the task in flight. Once its AddObject is sent the task
// is not retried, since the retry could make a second instance; a fault to
// the AddObject itself goes through handleFault instead.
func (s *Server) failCurrent(sess *session, code, msg string, retry bool) {
	_, adding := s.currentRPC(sess).(*AddObject)
	sess.mu.Lock()
	made := sess.added != ""
	sess.mu.Unlock()
	if adding {
		msg = addUnanswered + " (" + msg + ")"
	}
	s.failTask(sess, sess.takeTask(), code, msg, retry && !made && !adding)
}

func (sess *session) taskKind() models.ACSTaskKind {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.task == nil {
		return ""
	}
	return sess.task.Kind
}
