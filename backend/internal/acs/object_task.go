package acs

import (
	"errors"
	"strconv"
)

// errNoInstance is an AddObjectResponse that does not say what it made.
var errNoInstance = errors.New("acs: AddObjectResponse carries no instance number")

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

// failCurrent fails the task in flight. Once its AddObject has made an
// instance it is not retried, since the retry would make another.
func (s *Server) failCurrent(sess *session, code, msg string, retry bool) {
	sess.mu.Lock()
	made := sess.added != ""
	sess.mu.Unlock()
	s.failTask(sess, sess.takeTask(), code, msg, retry && !made)
}
