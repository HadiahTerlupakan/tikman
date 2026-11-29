package acs

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/tikman/olt-provisioning/internal/models"
	"github.com/tikman/olt-provisioning/internal/utils"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Data model roots of the two TR-069 trees.
const (
	rootTR098  = "InternetGatewayDevice."
	rootTR181  = "Device."
	modelTR098 = "tr098"
	modelTR181 = "tr181"
)

const (
	eventBoot      = "1 BOOT"
	eventBootstrap = "0 BOOTSTRAP"
	paramBatchSize = 500
)

// secretSuffixes mark parameters whose values are stored encrypted. Matched
// case-insensitively, since vendor extensions spell them as they like.
var secretSuffixes = []string{"password", "passphrase", "presharedkey", "wepkey", "radiuskey", "secret", "psk"}

// ErrNoDevice is returned when no device matches.
var ErrNoDevice = errors.New("acs: no such device")

// Store keeps devices, their parameters and their tasks. Key encrypts secrets.
type Store struct {
	DB  *gorm.DB
	Key string
}

// DeviceKey is a CPE's identity: oui-productclass-serial.
func DeviceKey(id DeviceID) string {
	return id.OUI + "-" + id.ProductClass + "-" + id.SerialNumber
}

// Root returns the data model root a device's paths start with.
func Root(dataModel string) string {
	if dataModel == modelTR181 {
		return rootTR181
	}
	return rootTR098
}

// DeviceByUsername finds the device that owns a CWMP username, current or pending.
func (s *Store) DeviceByUsername(u string) (*models.ACSDevice, error) {
	if u == "" {
		return nil, ErrNoDevice
	}
	var d models.ACSDevice
	err := s.DB.Where("cwmp_username = ? OR pending_username = ?", u, u).First(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNoDevice
	}
	return &d, err
}

// DeviceByKey finds a device by its DeviceKey.
func (s *Store) DeviceByKey(key string) (*models.ACSDevice, error) {
	return s.findDevice("device_key = ?", key)
}

// DeviceByID finds a device by its ID.
func (s *Store) DeviceByID(id uuid.UUID) (*models.ACSDevice, error) {
	return s.findDevice("id = ?", id)
}

func (s *Store) findDevice(query string, arg any) (*models.ACSDevice, error) {
	var d models.ACSDevice
	err := s.DB.Where(query, arg).First(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNoDevice
	}
	return &d, err
}

// UpsertFromInform records an Inform: the device (created if new, with created
// true), an event row and the parameters the Inform carried.
func (s *Store) UpsertFromInform(in *Inform, remoteIP string) (*models.ACSDevice, bool, error) {
	d, err := s.DeviceByKey(DeviceKey(in.DeviceID))
	created := errors.Is(err, ErrNoDevice)
	if err != nil && !created {
		return nil, false, err
	}
	if created {
		d = &models.ACSDevice{DeviceKey: DeviceKey(in.DeviceID), State: models.ACSStateQuarantined}
	}
	if err := s.applyInform(d, in, remoteIP); err != nil {
		return nil, false, err
	}
	if err := s.DB.Save(d).Error; err != nil {
		return nil, false, err
	}
	events, _ := json.Marshal(in.Events)
	if err := s.DB.Create(&models.ACSEvent{DeviceID: d.ID, Events: events, RemoteIP: remoteIP, At: time.Now()}).Error; err != nil {
		return nil, false, err
	}
	return d, created, s.SaveValues(d.ID, in.ParameterList)
}

func (s *Store) applyInform(d *models.ACSDevice, in *Inform, remoteIP string) error {
	now := time.Now()
	d.OUI, d.ProductClass = in.DeviceID.OUI, in.DeviceID.ProductClass
	d.SerialNumber, d.Manufacturer = in.DeviceID.SerialNumber, in.DeviceID.Manufacturer
	d.RemoteIP, d.LastInformAt = remoteIP, &now
	if hasEvent(in.Events, eventBoot) {
		d.LastBootAt = &now
	}
	for _, p := range in.ParameterList {
		applyInformParam(d, p)
	}
	if d.ONTID != nil {
		return nil
	}
	ontID, err := LinkONT(s.DB, d.SerialNumber)
	if err != nil || ontID == nil {
		return err
	}
	// An ONT another device holds stays with it: linking a refused claimant,
	// or a bare-suffix serial, would lock the owner out of its next bootstrap.
	held, err := s.ONTHeld(*ontID, d.DeviceKey)
	if err != nil || held {
		return err
	}
	d.ONTID = ontID
	return nil
}

// ONTHeld reports whether a device other than key is linked to the ONT.
func (s *Store) ONTHeld(ontID uuid.UUID, key string) (bool, error) {
	var n int64
	err := s.DB.Model(&models.ACSDevice{}).Where("ont_id = ? AND device_key <> ?", ontID, key).Count(&n).Error
	return n > 0, err
}

func applyInformParam(d *models.ACSDevice, p ParamValue) {
	switch {
	case strings.HasPrefix(p.Name, rootTR098):
		d.DataModel = modelTR098
	case strings.HasPrefix(p.Name, rootTR181):
		d.DataModel = modelTR181
	}
	switch {
	case strings.HasSuffix(p.Name, ".DeviceInfo.SoftwareVersion"):
		d.SoftwareVersion = p.Value
	case strings.HasSuffix(p.Name, ".ManagementServer.ConnectionRequestURL"):
		d.CRURL = p.Value
	}
}

func hasEvent(events []string, code string) bool {
	for _, e := range events {
		if e == code {
			return true
		}
	}
	return false
}

// IsSecret reports whether a parameter path names a value stored encrypted.
func IsSecret(path string) bool {
	last := strings.ToLower(path[strings.LastIndexByte(path, '.')+1:])
	for _, suffix := range secretSuffixes {
		if strings.HasSuffix(last, suffix) {
			return true
		}
	}
	return false
}

// dedupe keeps the last entry of each name. CPEs do repeat a name in one
// message, and Postgres refuses an upsert that touches a row twice.
func dedupe[T any](ps []T, name func(T) string) []T {
	at := make(map[string]int, len(ps))
	out := make([]T, 0, len(ps))
	for _, p := range ps {
		if i, seen := at[name(p)]; seen {
			out[i] = p
			continue
		}
		at[name(p)] = len(out)
		out = append(out, p)
	}
	return out
}

func dedupeValues(ps []ParamValue) []ParamValue {
	return dedupe(ps, func(p ParamValue) string { return p.Name })
}

func dedupeNames(ps []ParamInfo) []ParamInfo {
	return dedupe(ps, func(p ParamInfo) string { return p.Name })
}

// SaveValues stores parameter values, encrypting the secret ones.
func (s *Store) SaveValues(deviceID uuid.UUID, ps []ParamValue) error {
	ps = dedupeValues(ps)
	if len(ps) == 0 {
		return nil
	}
	rows := make([]models.ACSParameter, 0, len(ps))
	for _, p := range ps {
		row := models.ACSParameter{DeviceID: deviceID, Path: p.Name, Value: p.Value, Type: p.Type, Secret: IsSecret(p.Name), UpdatedAt: time.Now()}
		if row.Secret && row.Value != "" {
			enc, err := utils.Encrypt(row.Value, s.Key)
			if err != nil {
				return err
			}
			row.Value = enc
		}
		rows = append(rows, row)
	}
	upsert := clause.OnConflict{
		Columns:   []clause.Column{{Name: "device_id"}, {Name: "path"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "type", "secret", "updated_at"}),
	}
	return s.DB.Clauses(upsert).CreateInBatches(rows, paramBatchSize).Error
}

// SaveNames stores which parameters exist and are writable, keeping values.
func (s *Store) SaveNames(deviceID uuid.UUID, ps []ParamInfo) error {
	ps = dedupeNames(ps)
	if len(ps) == 0 {
		return nil
	}
	rows := make([]models.ACSParameter, 0, len(ps))
	for _, p := range ps {
		writable := p.Writable
		rows = append(rows, models.ACSParameter{DeviceID: deviceID, Path: p.Name, Writable: &writable, Secret: IsSecret(p.Name), UpdatedAt: time.Now()})
	}
	upsert := clause.OnConflict{
		Columns:   []clause.Column{{Name: "device_id"}, {Name: "path"}},
		DoUpdates: clause.AssignmentColumns([]string{"writable"}),
	}
	return s.DB.Clauses(upsert).CreateInBatches(rows, paramBatchSize).Error
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// DeleteSubtree drops the stored parameters under prefix, once the CPE has
// deleted that object.
func (s *Store) DeleteSubtree(deviceID uuid.UUID, prefix string) error {
	return s.DB.Where(`device_id = ? AND path LIKE ? ESCAPE '\'`, deviceID, likeEscaper.Replace(prefix)+"%").
		Delete(&models.ACSParameter{}).Error
}

// DevicePassword decrypts a device's CWMP password.
func (s *Store) DevicePassword(d *models.ACSDevice) (string, error) {
	return utils.Decrypt(d.CWMPPasswordEnc, s.Key)
}

// CRPassword decrypts a device's Connection Request password.
func (s *Store) CRPassword(d *models.ACSDevice) (string, error) {
	return utils.Decrypt(d.CRPasswordEnc, s.Key)
}

// SetPending stores a credential about to be sent to the CPE.
func (s *Store) SetPending(id uuid.UUID, user, pass, crUser, crPass string) error {
	enc, err := utils.Encrypt(pass, s.Key)
	if err != nil {
		return err
	}
	crEnc, err := utils.Encrypt(crPass, s.Key)
	if err != nil {
		return err
	}
	return s.DB.Model(&models.ACSDevice{}).Where("id = ?", id).Updates(map[string]any{
		"pending_username": user, "pending_password_enc": enc,
		"pending_cr_username": crUser, "pending_cr_password_enc": crEnc,
	}).Error
}

// PromotePending makes the pending credential the device's own and activates it.
func (s *Store) PromotePending(id uuid.UUID) error {
	return s.DB.Model(&models.ACSDevice{}).Where("id = ? AND pending_username <> ''", id).Updates(map[string]any{
		"cwmp_username":        gorm.Expr("pending_username"),
		"cwmp_password_enc":    gorm.Expr("pending_password_enc"),
		"cr_username":          gorm.Expr("pending_cr_username"),
		"cr_password_enc":      gorm.Expr("pending_cr_password_enc"),
		"pending_username":     "",
		"pending_password_enc": "", "pending_cr_username": "", "pending_cr_password_enc": "",
		"state": models.ACSStateActive,
	}).Error
}

// ResetCredentials forgets a device's credentials, current and pending, so
// it can be given new ones.
func (s *Store) ResetCredentials(id uuid.UUID) error {
	return s.DB.Model(&models.ACSDevice{}).Where("id = ?", id).Updates(map[string]any{
		"cwmp_username": "", "cwmp_password_enc": "", "cr_username": "", "cr_password_enc": "",
		"pending_username": "", "pending_password_enc": "", "pending_cr_username": "", "pending_cr_password_enc": "",
	}).Error
}

// PendingPassword decrypts a device's pending CWMP password.
func (s *Store) PendingPassword(d *models.ACSDevice) (string, error) {
	return utils.Decrypt(d.PendingPasswordEnc, s.Key)
}

// SetCredentials stores a device's own credentials and activates it.
func (s *Store) SetCredentials(id uuid.UUID, user, pass, crUser, crPass string) error {
	if err := s.SetPending(id, user, pass, crUser, crPass); err != nil {
		return err
	}
	return s.PromotePending(id)
}

// PurgeEvents deletes inform history older than before.
func (s *Store) PurgeEvents(before time.Time) (int64, error) {
	res := s.DB.Where("at < ?", before).Delete(&models.ACSEvent{})
	return res.RowsAffected, res.Error
}
