package acs

import (
	"crypto/rand"
	"encoding/base64"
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
		if err := ensurePending(s, d); err != nil {
			return err
		}
		if err := enqueueOnce(s, d, models.ACSTaskRotateCredentials); err != nil {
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
	return enqueueOnce(s, d, models.ACSTaskRefresh)
}

func enqueueOnce(s *Store, d *models.ACSDevice, kind models.ACSTaskKind) error {
	queued, err := s.HasQueued(d.ID, kind)
	if err != nil || queued {
		return err
	}
	return s.Enqueue(d.ID, kind, nil)
}

// ensurePending gives a device a pending credential unless it has one. The
// suffix keeps two CPEs that share a serial under different OUIs apart.
func ensurePending(s *Store, d *models.ACSDevice) error {
	if d.PendingUsername != "" {
		return nil
	}
	suffix := "-" + randomHex(usernameSuffixBytes)
	d.PendingUsername = "acs-" + d.SerialNumber + suffix
	return s.SetPending(d.ID, d.PendingUsername, randomSecret(), "cr-"+d.SerialNumber+suffix, randomSecret())
}

func randomSecret() string {
	b := make([]byte, passwordBytes)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported platforms
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// rotateRPC is the SetParameterValues that gives a CPE its pending credential.
func rotateRPC(t *models.ACSTask, d *models.ACSDevice, key string) ([]any, error) {
	if d.PendingUsername == "" {
		return nil, errBadPayload
	}
	pass, err := utils.Decrypt(d.PendingPasswordEnc, key)
	if err != nil {
		return nil, err
	}
	crPass, err := utils.Decrypt(d.PendingCRPasswordEnc, key)
	if err != nil {
		return nil, err
	}
	user, passPath, crUser, crPassPath, enable, interval := ManagementPaths(d.DataModel)
	return []any{&SetParameterValues{Key: t.ID.String()[:parameterKeyLen], Params: []ParamValue{
		{Name: user, Value: d.PendingUsername, Type: xsdString},
		{Name: passPath, Value: pass, Type: xsdString},
		{Name: crUser, Value: d.PendingCRUsername, Type: xsdString},
		{Name: crPassPath, Value: crPass, Type: xsdString},
		{Name: enable, Value: "true", Type: "xsd:boolean"},
		{Name: interval, Value: strconv.Itoa(periodicInformInterval), Type: "xsd:unsignedInt"},
	}}}, nil
}

// spvApplyAfterReboot is SetParameterValuesResponse Status 1.
const spvApplyAfterReboot = 1

// completeRotation acts on the CPE accepting its credential: in force now,
// it becomes the device's own; applied only after a reboot, the CPE is
// rebooted and the credential stays pending until the CPE informs with it.
func completeRotation(s *Store, t *models.ACSTask, status int) error {
	if status == spvApplyAfterReboot {
		return s.Enqueue(t.DeviceID, models.ACSTaskReboot, nil)
	}
	return s.PromotePending(t.DeviceID)
}
