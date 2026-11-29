package acs

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"

	"github.com/tikman/olt-provisioning/internal/models"
	"github.com/tikman/olt-provisioning/internal/utils"
	"go.uber.org/zap"
)

// noRetryFaults are CWMP faults retrying cannot fix: internal error, invalid
// arguments, invalid parameter name.
var noRetryFaults = map[string]bool{"9002": true, "9003": true, "9005": true}

// errBadPayload is a task whose payload cannot become an RPC.
var errBadPayload = errors.New("acs: task payload is invalid")

const (
	parameterKeyLen = 8
	xsdString       = "xsd:string"
)

// payloadParam is one value to set. A Secret value is ciphertext under the
// store key, so a password never waits in acs_tasks in clear.
type payloadParam struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Type   string `json:"type"`
	Secret bool   `json:"secret,omitempty"`
}

// taskPayload is the JSON of every task kind; each kind reads its own fields.
type taskPayload struct {
	Names  []string       `json:"names"`
	Params []payloadParam `json:"params"`
	Path   string         `json:"path"`
}

// taskRPCs is the RPC sequence that carries out a task; key decrypts the
// secrets a task carries.
func taskRPCs(t *models.ACSTask, d *models.ACSDevice, key string) ([]any, error) {
	if t.Kind == models.ACSTaskRotateCredentials {
		return rotateRPC(t, d, key)
	}
	var p taskPayload
	if len(t.Payload) > 0 {
		if err := json.Unmarshal(t.Payload, &p); err != nil {
			return nil, fmt.Errorf("%w: %v", errBadPayload, err)
		}
	}
	paramKey := t.ID.String()[:parameterKeyLen]
	switch t.Kind {
	case models.ACSTaskRefresh:
		root := Root(d.DataModel)
		return []any{&GetParameterNames{Path: root}, &GetParameterValues{Names: []string{root}}}, nil
	case models.ACSTaskGet:
		return nonEmpty(len(p.Names), &GetParameterValues{Names: p.Names})
	case models.ACSTaskSet:
		params, err := toParamValues(p.Params, key)
		if err != nil {
			return nil, err
		}
		return nonEmpty(len(params), &SetParameterValues{Params: params, Key: paramKey})
	case models.ACSTaskAddObject:
		params, err := toParamValues(p.Params, key)
		if err != nil {
			return nil, err
		}
		return nonEmpty(len(p.Path), &AddObject{Path: p.Path, Key: paramKey, params: params})
	case models.ACSTaskDeleteObject:
		return nonEmpty(len(p.Path), &DeleteObject{Path: p.Path, Key: paramKey})
	case models.ACSTaskReboot:
		return []any{&Reboot{Key: paramKey}}, nil
	case models.ACSTaskFactoryReset:
		return []any{&FactoryReset{}}, nil
	}
	return nil, fmt.Errorf("%w: unknown kind %q", errBadPayload, t.Kind)
}

func nonEmpty(n int, rpc any) ([]any, error) {
	if n == 0 {
		return nil, errBadPayload
	}
	return []any{rpc}, nil
}

func toParamValues(ps []payloadParam, key string) ([]ParamValue, error) {
	out := make([]ParamValue, len(ps))
	for i, p := range ps {
		value := p.Value
		if p.Secret {
			plain, err := utils.Decrypt(p.Value, key)
			if err != nil {
				return nil, fmt.Errorf("%w: %s does not decrypt", errBadPayload, p.Name)
			}
			value = plain
		}
		out[i] = ParamValue{Name: p.Name, Value: value, Type: p.Type}
	}
	return out, nil
}

// expectedResponse is the response type each RPC must be answered with.
var expectedResponse = map[reflect.Type]reflect.Type{
	reflect.TypeOf(&GetParameterNames{}):  reflect.TypeOf(&GetParameterNamesResponse{}),
	reflect.TypeOf(&GetParameterValues{}): reflect.TypeOf(&GetParameterValuesResponse{}),
	reflect.TypeOf(&SetParameterValues{}): reflect.TypeOf(&SetParameterValuesResponse{}),
	reflect.TypeOf(&AddObject{}):          reflect.TypeOf(&AddObjectResponse{}),
	reflect.TypeOf(&DeleteObject{}):       reflect.TypeOf(&DeleteObjectResponse{}),
	reflect.TypeOf(&Reboot{}):             reflect.TypeOf(&RebootResponse{}),
	reflect.TypeOf(&FactoryReset{}):       reflect.TypeOf(&FactoryResetResponse{}),
}

// sendNext sends the session's next RPC, claiming a task when the current one
// is done, or ends the session when nothing is left.
func (s *Server) sendNext(w http.ResponseWriter, sess *session) {
	for sess.rpcCount < maxRPCs {
		rpc := s.currentRPC(sess)
		if rpc == nil && !s.claim(sess) {
			break
		}
		if rpc == nil {
			continue
		}
		sess.rpcCount++
		s.reply(w, sess, s.nextID(sess), rpc)
		return
	}
	s.finish(w, sess)
}

func (s *Server) currentRPC(sess *session) any {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.task == nil || sess.step >= len(sess.rpcs) {
		return nil
	}
	return sess.rpcs[sess.step]
}

// claim loads the device's next task into the session; false means none.
func (s *Server) claim(sess *session) bool {
	for {
		task, err := s.Store.NextTask(sess.deviceID, sess.retried...)
		if err != nil {
			s.Logger.Error("Claiming task", zap.Error(err))
			return false
		}
		if task == nil {
			return false
		}
		d, err := s.Store.DeviceByID(sess.deviceID)
		if err != nil {
			s.failTask(sess, task, "", err.Error(), true)
			return false
		}
		rpcs, err := taskRPCs(task, d, s.Store.Key)
		if err != nil {
			s.failTask(sess, task, "", err.Error(), false)
			continue
		}
		sess.mu.Lock()
		sess.task, sess.rpcs, sess.step = task, rpcs, 0
		sess.mu.Unlock()
		return true
	}
}

// handleResponse records the CPE's answer to the RPC in flight.
func (s *Server) handleResponse(sess *session, body any) {
	rpc := s.currentRPC(sess)
	if rpc == nil {
		s.Logger.Warn("Response with nothing in flight", zap.String("type", fmt.Sprintf("%T", body)))
		return
	}
	if s.finishRollback(sess, body) {
		return
	}
	if f, ok := body.(*Fault); ok {
		s.handleFault(sess, rpc, f)
		return
	}
	if reflect.TypeOf(body) != expectedResponse[reflect.TypeOf(rpc)] {
		s.failCurrent(sess, "", fmt.Sprintf("answered %T to %T", body, rpc), true)
		return
	}
	if err := s.apply(sess, body); err != nil {
		s.failCurrent(sess, "", err.Error(), true)
		return
	}
	s.advance(sess)
}

func (s *Server) apply(sess *session, body any) error {
	switch b := body.(type) {
	case *AddObjectResponse:
		return sess.followAdd(b.InstanceNumber)
	case *DeleteObjectResponse:
		if del, ok := s.currentRPC(sess).(*DeleteObject); ok {
			return s.Store.DeleteSubtree(sess.deviceID, del.Path)
		}
	case *GetParameterNamesResponse:
		return s.Store.SaveNames(sess.deviceID, b.Params)
	case *GetParameterValuesResponse:
		if get, ok := s.currentRPC(sess).(*GetParameterValues); ok {
			return s.Store.SaveValuesPruned(sess.deviceID, get.Names, b.Params)
		}
	case *SetParameterValuesResponse:
		sess.mu.Lock()
		task := sess.task
		sess.mu.Unlock()
		if task != nil && task.Kind == models.ACSTaskRotateCredentials {
			return completeRotation(s.Store, task, b.Status)
		}
		// The CPE took the values: store them, so the page shows them now
		// rather than after the next refresh.
		if set, ok := s.currentRPC(sess).(*SetParameterValues); ok {
			return s.Store.SaveValues(sess.deviceID, set.Params)
		}
	}
	return nil
}

func (s *Server) advance(sess *session) {
	sess.mu.Lock()
	sess.step++
	done := sess.step >= len(sess.rpcs)
	sess.mu.Unlock()
	if !done {
		return
	}
	task := sess.takeTask()
	if task == nil {
		return
	}
	if err := s.Store.FinishTask(task.ID); err != nil {
		s.Logger.Error("Finishing task", zap.String("task", task.ID.String()), zap.Error(err))
	}
}

func (s *Server) failTask(sess *session, task *models.ACSTask, code, msg string, retry bool) {
	if task == nil {
		return
	}
	sess.mu.Lock()
	sess.retried = append(sess.retried, task.ID)
	sess.mu.Unlock()
	if err := s.Store.FailTask(task.ID, code, msg, retry); err != nil {
		s.Logger.Error("Failing task", zap.String("task", task.ID.String()), zap.Error(err))
	}
}
