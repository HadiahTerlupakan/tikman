package services

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/tikman/olt-provisioning/internal/acs"
	"github.com/tikman/olt-provisioning/internal/models"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// acsOnlineWindow is two missed 300 s periodic informs plus slack.
const acsOnlineWindow = 11 * time.Minute

const (
	acsMaxParameters = 2000
	acsDetailTasks   = 20
	acsDetailEvents  = 10
)

// ErrACSDeviceNotFound is returned when no ACS device has the id.
var ErrACSDeviceNotFound = errors.New("acs device not found")

// ACSDeviceService reads the devices acsd manages and queues work for them.
type ACSDeviceService struct {
	db     *gorm.DB
	store  *acs.Store
	wake   func(ctx context.Context, deviceID uuid.UUID) error
	audit  *AuditService
	logger *zap.Logger
}

// NewACSDeviceService builds the service. wake asks acsd to send the device a
// Connection Request.
func NewACSDeviceService(db *gorm.DB, store *acs.Store, wake func(ctx context.Context, deviceID uuid.UUID) error, audit *AuditService, logger *zap.Logger) *ACSDeviceService {
	return &ACSDeviceService{db: db, store: store, wake: wake, audit: audit, logger: logger}
}

// ACSDeviceRow is one line of the device list.
type ACSDeviceRow struct {
	ID              uuid.UUID             `json:"id"`
	SerialNumber    string                `json:"serial_number"`
	Manufacturer    string                `json:"manufacturer"`
	ProductClass    string                `json:"product_class"`
	SoftwareVersion string                `json:"software_version"`
	State           models.ACSDeviceState `json:"state"`
	RemoteIP        string                `json:"remote_ip"`
	LastInformAt    *time.Time            `json:"last_inform_at,omitempty"`
	ONTID           *uuid.UUID            `json:"ont_id"`
	Online          bool                  `json:"online"`
	PPPoEUsername   string                `json:"pppoe_username"`
	RxDBm           *float64              `json:"rx_dbm,omitempty"`
}

// ACSDeviceDetail is one device's page.
type ACSDeviceDetail struct {
	ACSDeviceRow
	DataModel  string            `json:"data_model"`
	LastBootAt *time.Time        `json:"last_boot_at,omitempty"`
	CRURL      string            `json:"cr_url"`
	Summary    ACSSummary        `json:"summary"`
	Tasks      []models.ACSTask  `json:"tasks"`
	Events     []models.ACSEvent `json:"events"`
}

func acsRow(d *models.ACSDevice, s ACSSummary) ACSDeviceRow {
	row := ACSDeviceRow{
		ID: d.ID, SerialNumber: d.SerialNumber, Manufacturer: d.Manufacturer, ProductClass: d.ProductClass,
		SoftwareVersion: d.SoftwareVersion, State: d.State, RemoteIP: d.RemoteIP, LastInformAt: d.LastInformAt, ONTID: d.ONTID,
		Online: d.LastInformAt != nil && time.Since(*d.LastInformAt) <= acsOnlineWindow,
	}
	for _, w := range s.WAN {
		if w.Kind == "ppp" && w.Username != "" {
			row.PPPoEUsername = w.Username
			break
		}
	}
	if s.Optical != nil {
		row.RxDBm = s.Optical.RxDBm
	}
	return row
}

// List returns every device with the columns the list page shows. It reads
// only the parameters those columns need, not each device's whole tree.
func (s *ACSDeviceService) List() ([]ACSDeviceRow, error) {
	var devices []models.ACSDevice
	if err := s.db.Select("id, serial_number, manufacturer, product_class, software_version, state, remote_ip, last_inform_at, ont_id").
		Order("serial_number").Find(&devices).Error; err != nil {
		return nil, err
	}
	rows := make([]ACSDeviceRow, 0, len(devices))
	if len(devices) == 0 {
		return rows, nil
	}
	// No device_id filter: List reads every device anyway, and binding one id
	// per device would hit the driver's parameter limit as the fleet grows.
	// shortcut: a sequential scan of acs_parameters; add a partial index on
	// these two LIKEs when /acs gets slow with hundreds of CPEs on acsd.
	var params []models.ACSParameter
	if err := s.db.Select("device_id, path, value").Where("secret = ? AND (path LIKE ? OR path LIKE ?)", false,
		"%.WANPPPConnection.%.Username", "%WANPONInterfaceConfig.RXPower").Find(&params).Error; err != nil {
		return nil, err
	}
	byDevice := map[uuid.UUID][]models.ACSParameter{}
	for _, p := range params {
		byDevice[p.DeviceID] = append(byDevice[p.DeviceID], p)
	}
	for i := range devices {
		rows = append(rows, acsRow(&devices[i], SummarizeACS(byDevice[devices[i].ID])))
	}
	return rows, nil
}

func (s *ACSDeviceService) device(id uuid.UUID) (*models.ACSDevice, error) {
	d, err := s.store.DeviceByID(id)
	if errors.Is(err, acs.ErrNoDevice) {
		return nil, ErrACSDeviceNotFound
	}
	return d, err
}

// Get returns one device with its summary, recent tasks and recent informs.
// Task payloads are left out: a set task's payload may carry a secret.
func (s *ACSDeviceService) Get(id uuid.UUID) (*ACSDeviceDetail, error) {
	d, err := s.device(id)
	if err != nil {
		return nil, err
	}
	var params []models.ACSParameter
	if err := s.db.Where("device_id = ? AND secret = ?", id, false).Find(&params).Error; err != nil {
		return nil, err
	}
	summary := SummarizeACS(params)
	detail := &ACSDeviceDetail{ACSDeviceRow: acsRow(d, summary), DataModel: d.DataModel, LastBootAt: d.LastBootAt, CRURL: d.CRURL, Summary: summary}
	if err := s.db.Omit("payload").Where("device_id = ?", id).Order("created_at DESC").Limit(acsDetailTasks).Find(&detail.Tasks).Error; err != nil {
		return nil, err
	}
	if err := s.db.Where("device_id = ?", id).Order("at DESC").Limit(acsDetailEvents).Find(&detail.Events).Error; err != nil {
		return nil, err
	}
	return detail, nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Parameters returns a device's stored parameters under prefix, ordered by
// path. Secret values are never returned, only that they are secret.
func (s *ACSDeviceService) Parameters(id uuid.UUID, prefix string) ([]models.ACSParameter, error) {
	if _, err := s.device(id); err != nil {
		return nil, err
	}
	var params []models.ACSParameter
	if err := s.db.Where(`device_id = ? AND path LIKE ? ESCAPE '\'`, id, likeEscaper.Replace(prefix)+"%").
		Order("path").Limit(acsMaxParameters).Find(&params).Error; err != nil {
		return nil, err
	}
	for i := range params {
		// By name too: a row stored before the classifier knew it says false.
		if params[i].Secret || acs.IsSecret(params[i].Path) {
			params[i].Value, params[i].Secret = "", true
		}
	}
	return params, nil
}
