package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// ACSDeviceState is whether the ACS works with a CPE at all.
type ACSDeviceState string

// The ACS device states. A device starts quarantined: until it is known to be
// one of ours, it gets no tasks.
const (
	ACSStateQuarantined ACSDeviceState = "quarantined"
	ACSStateActive      ACSDeviceState = "active"
	ACSStateDisabled    ACSDeviceState = "disabled"
)

// ACSDevice is a CPE that has informed the ACS (TR-069).
type ACSDevice struct {
	ID uuid.UUID `gorm:"type:uuid;primary_key" json:"id"`
	// DeviceKey is oui-productclass-serial, the identity TR-069 gives a CPE.
	DeviceKey       string         `gorm:"type:varchar(200);not null;uniqueIndex" json:"device_key"`
	OUI             string         `gorm:"column:oui;type:varchar(16)" json:"oui"`
	ProductClass    string         `gorm:"type:varchar(100)" json:"product_class"`
	SerialNumber    string         `gorm:"type:varchar(64);index" json:"serial_number"`
	Manufacturer    string         `gorm:"type:varchar(100)" json:"manufacturer"`
	DataModel       string         `gorm:"type:varchar(10)" json:"data_model"`
	SoftwareVersion string         `gorm:"type:varchar(100)" json:"software_version"`
	RemoteIP        string         `gorm:"type:varchar(45)" json:"remote_ip"`
	LastInformAt    *time.Time     `json:"last_inform_at,omitempty"`
	LastBootAt      *time.Time     `json:"last_boot_at,omitempty"`
	ONTID           *uuid.UUID     `gorm:"column:ont_id;type:uuid;index" json:"ont_id,omitempty"`
	State           ACSDeviceState `gorm:"type:varchar(20);not null;default:quarantined;index" json:"state"`
	// Partial for the reason given on ONT.SerialNumber: a device not yet
	// rotated has no username, and "" must not collide.
	CWMPUsername    string `gorm:"column:cwmp_username;type:varchar(100);uniqueIndex:idx_acs_devices_cwmp_username,where:cwmp_username <> ''" json:"-"`
	CWMPPasswordEnc string `gorm:"column:cwmp_password_enc;type:text" json:"-"`
	// Pending* is a credential sent to the CPE and not yet seen in use. Both
	// it and the current one are accepted until the CPE informs with it,
	// because the CPE may have applied it without its answer reaching us.
	PendingUsername      string    `gorm:"column:pending_username;type:varchar(100);uniqueIndex:idx_acs_devices_pending_username,where:pending_username <> ''" json:"-"`
	PendingPasswordEnc   string    `gorm:"column:pending_password_enc;type:text" json:"-"`
	PendingCRUsername    string    `gorm:"column:pending_cr_username;type:varchar(100)" json:"-"`
	PendingCRPasswordEnc string    `gorm:"column:pending_cr_password_enc;type:text" json:"-"`
	CRURL                string    `gorm:"column:cr_url;type:text" json:"cr_url"`
	CRUsername           string    `gorm:"column:cr_username;type:varchar(100)" json:"-"`
	CRPasswordEnc        string    `gorm:"column:cr_password_enc;type:text" json:"-"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// BeforeCreate assigns the UUID.
func (d *ACSDevice) BeforeCreate(tx *gorm.DB) error {
	if d.ID == uuid.Nil {
		d.ID = uuid.New()
	}
	return nil
}

// TableName names the table.
func (ACSDevice) TableName() string { return "acs_devices" }

// ACSParameter is one value of a CPE's parameter tree.
type ACSParameter struct {
	DeviceID uuid.UUID `gorm:"type:uuid;primaryKey" json:"device_id"`
	Path     string    `gorm:"type:varchar(512);primaryKey" json:"path"`
	Value    string    `gorm:"type:text" json:"value"`
	Type     string    `gorm:"type:varchar(32)" json:"type"`
	Writable *bool     `json:"writable,omitempty"`
	// Secret marks a value stored encrypted (passwords, WiFi keys).
	Secret    bool      `gorm:"not null;default:false" json:"secret"`
	UpdatedAt time.Time `json:"updated_at"`
}

// TableName names the table.
func (ACSParameter) TableName() string { return "acs_parameters" }

// ACSTaskKind is what a task asks of a CPE.
type ACSTaskKind string

// The task kinds.
const (
	ACSTaskRefresh           ACSTaskKind = "refresh"
	ACSTaskGet               ACSTaskKind = "get"
	ACSTaskSet               ACSTaskKind = "set"
	ACSTaskAddObject         ACSTaskKind = "add_object"
	ACSTaskDeleteObject      ACSTaskKind = "delete_object"
	ACSTaskReboot            ACSTaskKind = "reboot"
	ACSTaskFactoryReset      ACSTaskKind = "factory_reset"
	ACSTaskRotateCredentials ACSTaskKind = "rotate_credentials"
)

// ACSTaskStatus is where a task is in its life.
type ACSTaskStatus string

// The task statuses.
const (
	ACSTaskQueued  ACSTaskStatus = "queued"
	ACSTaskSent    ACSTaskStatus = "sent"
	ACSTaskDone    ACSTaskStatus = "done"
	ACSTaskFailed  ACSTaskStatus = "failed"
	ACSTaskExpired ACSTaskStatus = "expired"
)

// ACSTask is work queued for a CPE, run in its next session.
type ACSTask struct {
	ID          uuid.UUID      `gorm:"type:uuid;primary_key" json:"id"`
	DeviceID    uuid.UUID      `gorm:"type:uuid;not null;index:idx_acs_tasks_device_status,priority:1" json:"device_id"`
	Kind        ACSTaskKind    `gorm:"type:varchar(32);not null" json:"kind"`
	Payload     datatypes.JSON `gorm:"type:jsonb" json:"payload,omitempty"`
	Status      ACSTaskStatus  `gorm:"type:varchar(16);not null;default:queued;index:idx_acs_tasks_device_status,priority:2" json:"status"`
	Attempts    int            `gorm:"not null;default:0" json:"attempts"`
	FaultCode   string         `gorm:"type:varchar(16)" json:"fault_code,omitempty"`
	FaultString string         `gorm:"type:text" json:"fault_string,omitempty"`
	CreatedBy   *uuid.UUID     `gorm:"type:uuid" json:"created_by,omitempty"`
	CreatedAt   time.Time      `gorm:"index:idx_acs_tasks_device_status,priority:3" json:"created_at"`
	DoneAt      *time.Time     `json:"done_at,omitempty"`
}

// BeforeCreate assigns the UUID.
func (t *ACSTask) BeforeCreate(tx *gorm.DB) error {
	if t.ID == uuid.Nil {
		t.ID = uuid.New()
	}
	return nil
}

// TableName names the table.
func (ACSTask) TableName() string { return "acs_tasks" }

// ACSEvent is one Inform, kept for the device's history.
type ACSEvent struct {
	ID       uuid.UUID      `gorm:"type:uuid;primary_key" json:"id"`
	DeviceID uuid.UUID      `gorm:"type:uuid;not null;index" json:"device_id"`
	Events   datatypes.JSON `gorm:"type:jsonb" json:"events"`
	RemoteIP string         `gorm:"type:varchar(45)" json:"remote_ip"`
	At       time.Time      `gorm:"not null;index" json:"at"`
}

// BeforeCreate assigns the UUID.
func (e *ACSEvent) BeforeCreate(tx *gorm.DB) error {
	if e.ID == uuid.Nil {
		e.ID = uuid.New()
	}
	return nil
}

// TableName names the table.
func (ACSEvent) TableName() string { return "acs_events" }
