package acs

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strconv"

	"github.com/tikman/olt-provisioning/internal/models"
	"github.com/tikman/olt-provisioning/internal/utils"
)

const (
	// periodicInformInterval is how often a CPE checks in, in seconds; with
	// ~700 ONTs that is a few sessions a second.
	periodicInformInterval = 300
	passwordBytes          = 24
	usernameSuffixBytes    = 2
)

// rotatePayload is a rotate_credentials task. Passwords are encrypted, as
// they would otherwise sit in clear in acs_tasks.
type rotatePayload struct {
	Username      string `json:"username"`
	PasswordEnc   string `json:"password_enc"`
	CRUsername    string `json:"cr_username"`
	CRPasswordEnc string `json:"cr_password_enc"`
}

// ManagementPaths returns the ManagementServer parameters for a data model.
func ManagementPaths(dataModel string) (user, pass, crUser, crPass, periodicEnable, periodicInterval string) {
	ms := Root(dataModel) + "ManagementServer."
	return ms + "Username", ms + "Password", ms + "ConnectionRequestUsername", ms + "ConnectionRequestPassword",
		ms + "PeriodicInformEnable", ms + "PeriodicInformInterval"
}

// OnInform queues what a device needs after it has informed: its own
// credentials if it has none yet, and a full refresh after a (re)boot or when
// nothing beyond the Inform's own parameters is stored yet.
func OnInform(s *Store, d *models.ACSDevice, in *Inform) error {
	if d.CWMPUsername == "" {
		if err := enqueueOnce(s, d, models.ACSTaskRotateCredentials, newRotatePayload); err != nil {
			return err
		}
	}
	var params int64
	if err := s.DB.Model(&models.ACSParameter{}).Where("device_id = ?", d.ID).Count(&params).Error; err != nil {
		return err
	}
	if params > int64(len(in.ParameterList)) && !hasEvent(in.Events, eventBoot) && !hasEvent(in.Events, eventBootstrap) {
		return nil
	}
	return enqueueOnce(s, d, models.ACSTaskRefresh, nil)
}

func enqueueOnce(s *Store, d *models.ACSDevice, kind models.ACSTaskKind, payload func(*Store, *models.ACSDevice) (any, error)) error {
	queued, err := s.HasQueued(d.ID, kind)
	if err != nil || queued {
		return err
	}
	var p any
	if payload != nil {
		if p, err = payload(s, d); err != nil {
			return err
		}
	}
	return s.Enqueue(d.ID, kind, p)
}

func newRotatePayload(s *Store, d *models.ACSDevice) (any, error) {
	pass, err := utils.Encrypt(randomSecret(), s.Key)
	if err != nil {
		return nil, err
	}
	crPass, err := utils.Encrypt(randomSecret(), s.Key)
	if err != nil {
		return nil, err
	}
	// The suffix keeps two CPEs that share a serial under different OUIs apart.
	suffix := "-" + randomHex(usernameSuffixBytes)
	return rotatePayload{
		Username: "acs-" + d.SerialNumber + suffix, PasswordEnc: pass,
		CRUsername: "cr-" + d.SerialNumber + suffix, CRPasswordEnc: crPass,
	}, nil
}

func randomSecret() string {
	b := make([]byte, passwordBytes)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported platforms
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// rotateRPC is the SetParameterValues that gives a CPE its own credentials.
func rotateRPC(t *models.ACSTask, d *models.ACSDevice, key string) ([]any, error) {
	var p rotatePayload
	if err := json.Unmarshal(t.Payload, &p); err != nil || p.Username == "" {
		return nil, errBadPayload
	}
	pass, err := utils.Decrypt(p.PasswordEnc, key)
	if err != nil {
		return nil, err
	}
	crPass, err := utils.Decrypt(p.CRPasswordEnc, key)
	if err != nil {
		return nil, err
	}
	user, passPath, crUser, crPassPath, enable, interval := ManagementPaths(d.DataModel)
	return []any{&SetParameterValues{Key: t.ID.String()[:parameterKeyLen], Params: []ParamValue{
		{Name: user, Value: p.Username, Type: xsdString},
		{Name: passPath, Value: pass, Type: xsdString},
		{Name: crUser, Value: p.CRUsername, Type: xsdString},
		{Name: crPassPath, Value: crPass, Type: xsdString},
		{Name: enable, Value: "true", Type: "xsd:boolean"},
		{Name: interval, Value: strconv.Itoa(periodicInformInterval), Type: "xsd:unsignedInt"},
	}}}, nil
}

// completeRotation stores the credentials a CPE has accepted.
func completeRotation(s *Store, t *models.ACSTask) error {
	var p rotatePayload
	if err := json.Unmarshal(t.Payload, &p); err != nil {
		return err
	}
	pass, err := utils.Decrypt(p.PasswordEnc, s.Key)
	if err != nil {
		return err
	}
	crPass, err := utils.Decrypt(p.CRPasswordEnc, s.Key)
	if err != nil {
		return err
	}
	return s.SetCredentials(t.DeviceID, p.Username, pass, p.CRUsername, crPass)
}
