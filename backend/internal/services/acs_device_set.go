package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/tikman/olt-provisioning/internal/models"
	"github.com/tikman/olt-provisioning/internal/utils"
	"gorm.io/gorm"
)

var (
	// ErrACSInvalidChange is a WiFi or PPPoE change that fails validation; the
	// wrapped text says why, in the UI's language.
	ErrACSInvalidChange = errors.New("perubahan tidak valid")
	// ErrACSTargetMissing is a WiFi index or PPPoE connection the device's
	// stored tree does not have.
	ErrACSTargetMissing = errors.New("tidak ada di ONT")
)

// Limits from IEEE 802.11 (SSID up to 32 octets, WPA passphrase 8–63
// printable ASCII) and the 64 characters RADIUS PPPoE accounts here use.
const (
	maxSSIDBytes    = 32
	minWPAKeyLen    = 8
	maxWPAKeyLen    = 63
	maxPPPoEField   = 64
	beaconTypeOpen  = "Basic"
	xsdTypeString   = "xsd:string"
	xsdTypeBoolean  = "xsd:boolean"
	wlanKeyLeaf     = "PreSharedKey.1.KeyPassphrase"
	acsSetWiFiAudit = "acs_set_wifi"
	acsSetPPPAudit  = "acs_set_pppoe"
)

// ACSWifiChange is what to change on one SSID; nil leaves a field as it is.
type ACSWifiChange struct {
	SSID     *string `json:"ssid"`
	Password *string `json:"password"`
	Enabled  *bool   `json:"enabled"`
}

// ACSPPPoEChange is a new account for the PPP connection at Path (as the
// summary names it); an empty Password keeps the old one.
type ACSPPPoEChange struct {
	Path     string `json:"path"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type acsSetParam struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Type   string `json:"type"`
	Secret bool   `json:"secret,omitempty"`
}

func invalid(why string) error { return fmt.Errorf("%w: %s", ErrACSInvalidChange, why) }

func printableASCII(s string, spaceOK bool) bool {
	for _, r := range s {
		if r > '~' || r < ' ' || (!spaceOK && r == ' ') {
			return false
		}
	}
	return true
}

func (c ACSWifiChange) validate() error {
	if c.SSID == nil && c.Password == nil && c.Enabled == nil {
		return invalid("tidak ada yang diubah")
	}
	if c.SSID != nil && (*c.SSID == "" || len(*c.SSID) > maxSSIDBytes || strings.ContainsFunc(*c.SSID, func(r rune) bool { return r < ' ' })) {
		return invalid("nama WiFi harus 1–32 karakter")
	}
	if c.Password != nil && (len(*c.Password) < minWPAKeyLen || len(*c.Password) > maxWPAKeyLen || !printableASCII(*c.Password, true)) {
		return invalid("password WiFi harus 8–63 huruf, angka atau simbol biasa")
	}
	return nil
}

func (c ACSPPPoEChange) validate() error {
	if c.Username == "" || len(c.Username) > maxPPPoEField || !printableASCII(c.Username, false) {
		return invalid("user PPPoE harus 1–64 karakter tanpa spasi")
	}
	if len(c.Password) > maxPPPoEField || !printableASCII(c.Password, true) {
		return invalid("password PPPoE paling banyak 64 karakter biasa")
	}
	return nil
}

func (s *ACSDeviceService) summary(id uuid.UUID) (ACSSummary, error) {
	if _, err := s.device(id); err != nil {
		return ACSSummary{}, err
	}
	var params []models.ACSParameter
	if err := s.db.Where("device_id = ? AND secret = ?", id, false).Find(&params).Error; err != nil {
		return ACSSummary{}, err
	}
	return SummarizeACS(params), nil
}

func (s *ACSDeviceService) secretParam(name, plain string) (acsSetParam, error) {
	enc, err := utils.Encrypt(plain, s.store.Key)
	return acsSetParam{Name: name, Value: enc, Type: xsdTypeString, Secret: true}, err
}

// SetWiFi queues a change to the SSID with WLANConfiguration index.
func (s *ACSDeviceService) SetWiFi(ctx context.Context, id uuid.UUID, index int, c ACSWifiChange, actor uuid.UUID) (*ACSActionResult, error) {
	if err := c.validate(); err != nil {
		return nil, err
	}
	sum, err := s.summary(id)
	if err != nil {
		return nil, err
	}
	var wifi *ACSWifi
	for i := range sum.WiFi {
		if sum.WiFi[i].Index == index {
			wifi = &sum.WiFi[i]
		}
	}
	if wifi == nil {
		return nil, fmt.Errorf("%w: WiFi %d", ErrACSTargetMissing, index)
	}
	if c.Password != nil && wifi.Security == beaconTypeOpen {
		return nil, invalid("SSID ini tanpa keamanan WPA; password tidak akan berlaku")
	}
	params, before, after := []acsSetParam{}, map[string]interface{}{"index": index}, map[string]interface{}{"index": index}
	if c.SSID != nil {
		params = append(params, acsSetParam{Name: wifi.Path + "SSID", Value: *c.SSID, Type: xsdTypeString})
		before["ssid"], after["ssid"] = wifi.SSID, *c.SSID
	}
	if c.Enabled != nil {
		params = append(params, acsSetParam{Name: wifi.Path + "Enable", Value: boolParam(*c.Enabled), Type: xsdTypeBoolean})
		before["enabled"], after["enabled"] = wifi.Enabled, *c.Enabled
	}
	if c.Password != nil {
		p, err := s.secretParam(wifi.Path+wlanKeyLeaf, *c.Password)
		if err != nil {
			return nil, err
		}
		params = append(params, p)
		after["password_changed"] = true
	}
	return s.queueSet(ctx, id, params, actor, acsSetWiFiAudit, before, after)
}

// SetPPPoE queues a new account on the PPP connection the operator picked.
// The path must be one of the device's own PPP WANs, and never the TR-069
// management WAN, whose loss would cut acsd off from the device.
func (s *ACSDeviceService) SetPPPoE(ctx context.Context, id uuid.UUID, c ACSPPPoEChange, actor uuid.UUID) (*ACSActionResult, error) {
	if err := c.validate(); err != nil {
		return nil, err
	}
	sum, err := s.summary(id)
	if err != nil {
		return nil, err
	}
	var ppp *ACSWan
	for i := range sum.WAN {
		if sum.WAN[i].Kind == "ppp" && sum.WAN[i].Path == c.Path {
			ppp = &sum.WAN[i]
		}
	}
	if ppp == nil {
		return nil, fmt.Errorf("%w: koneksi PPPoE", ErrACSTargetMissing)
	}
	if strings.Contains(strings.ToUpper(ppp.Name), "TR069") {
		return nil, invalid("koneksi TR069 dipakai ACS dan tidak boleh diubah")
	}
	params := []acsSetParam{{Name: ppp.Path + "Username", Value: c.Username, Type: xsdTypeString}}
	after := map[string]interface{}{"username": c.Username}
	if c.Password != "" {
		p, err := s.secretParam(ppp.Path+"Password", c.Password)
		if err != nil {
			return nil, err
		}
		params = append(params, p)
		after["password_changed"] = true
	}
	return s.queueSet(ctx, id, params, actor, acsSetPPPAudit, map[string]interface{}{"username": ppp.Username}, after)
}

func (s *ACSDeviceService) queueSet(ctx context.Context, id uuid.UUID, params []acsSetParam, actor uuid.UUID, action string, before, after map[string]interface{}) (*ACSActionResult, error) {
	payload, err := json.Marshal(map[string]any{"params": params})
	if err != nil {
		return nil, err
	}
	task := &models.ACSTask{DeviceID: id, Kind: models.ACSTaskSet, Status: models.ACSTaskQueued, Payload: payload, CreatedBy: &actor}
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockActive(tx, id); err != nil {
			return err
		}
		return tx.Create(task).Error
	})
	if err != nil {
		return nil, err
	}
	task.Payload = nil
	return s.audited(ctx, &ACSActionResult{Task: task}, actor, action, id, before, after), nil
}

func boolParam(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
