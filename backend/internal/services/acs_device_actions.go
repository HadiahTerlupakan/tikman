package services

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/tikman/olt-provisioning/internal/acs"
	"github.com/tikman/olt-provisioning/internal/models"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ACSAction is what a user asks of a device from the ACS pages.
type ACSAction string

// The actions the pages offer.
const (
	ACSActionSummon  ACSAction = "summon"
	ACSActionRefresh ACSAction = "refresh"
	ACSActionReboot  ACSAction = "reboot"
)

const acsAuditResource = "acs_device"

// acsActionTasks maps each action to the task it queues; taskFor may turn
// summon's get into a refresh.
var acsActionTasks = map[ACSAction]models.ACSTaskKind{
	ACSActionSummon:  models.ACSTaskGet,
	ACSActionRefresh: models.ACSTaskRefresh,
	ACSActionReboot:  models.ACSTaskReboot,
}

var (
	// ErrACSDeviceNotActive is returned for an action on a device acsd does
	// not work with: quarantined or disabled.
	ErrACSDeviceNotActive = errors.New("acs device is not active")
	// ErrACSUnknownAction is returned for an action the pages do not offer.
	ErrACSUnknownAction = errors.New("unknown acs action")
)

// summonNames are the TR-098 subtrees the device page shows, read on a summon
// instead of the whole tree.
var summonNames = []string{
	"InternetGatewayDevice.DeviceInfo.UpTime",
	"InternetGatewayDevice.WANDevice.",
	"InternetGatewayDevice.LANDevice.1.WLANConfiguration.",
	"InternetGatewayDevice.LANDevice.1.Hosts.",
	"InternetGatewayDevice.LANDevice.1.LANEthernetInterfaceConfig.",
}

// ACSActionResult is the queued task and whether acsd was
// asked to wake the device now. Woken false means it runs at the next inform.
type ACSActionResult struct {
	Task  *models.ACSTask `json:"task,omitempty"`
	Woken bool            `json:"woken"`
}

// Act queues the action's task, unless one of that kind is already queued or
// sent, in which case that one is returned: a double-clicked reboot, or one
// clicked again while the CPE reboots, reboots once.
func (s *ACSDeviceService) Act(ctx context.Context, id uuid.UUID, action ACSAction, actor uuid.UUID) (*ACSActionResult, error) {
	kind, ok := acsActionTasks[action]
	if !ok {
		return nil, ErrACSUnknownAction
	}
	res := &ACSActionResult{}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := lockActive(tx, id); err != nil {
			return err
		}
		kind, payload, err := taskFor(tx, id, kind)
		if err != nil {
			return err
		}
		res.Task, err = queueOnce(tx, id, kind, payload, actor)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.audited(ctx, res, actor, "acs_"+string(action), id, nil, nil), nil
}

// lockActive locks the device row and refuses a device acsd does not work
// with. The lock serialises two clicks, so both cannot see "none queued".
func lockActive(tx *gorm.DB, id uuid.UUID) error {
	var d models.ACSDevice
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id, state").Where("id = ?", id).First(&d).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrACSDeviceNotFound
	}
	if err != nil {
		return err
	}
	if d.State != models.ACSStateActive {
		return ErrACSDeviceNotActive
	}
	return nil
}

// audited records the action and wakes the device. A failed wake is not an
// error: the task runs at the device's next periodic inform.
func (s *ACSDeviceService) audited(ctx context.Context, res *ACSActionResult, actor uuid.UUID, action string, id uuid.UUID, before, after map[string]interface{}) *ACSActionResult {
	_ = s.audit.Log(actor, action, acsAuditResource, id, before, after, "", "")
	if err := s.wake(ctx, id); err != nil {
		s.logger.Warn("ACS wake failed; the task waits for the next inform", zap.String("device_id", id.String()), zap.Error(err))
		return res
	}
	res.Woken = true
	return res
}

// taskFor turns summon's get into the names it reads; with none of them
// stored (never refreshed, or TR-181) it reads only the uptime.
func taskFor(tx *gorm.DB, id uuid.UUID, kind models.ACSTaskKind) (models.ACSTaskKind, []byte, error) {
	if kind != models.ACSTaskGet {
		return kind, nil, nil
	}
	var names []string
	for _, name := range summonNames {
		var n int64
		err := tx.Model(&models.ACSParameter{}).
			Where(`device_id = ? AND (path = ? OR path LIKE ? ESCAPE '\')`, id, name, likeEscaper.Replace(name)+"%").
			Limit(1).Count(&n).Error
		if err != nil {
			return "", nil, err
		}
		if n > 0 {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		// Never a full refresh here: summon is open to viewers and refresh is
		// not. UpTime exists in both data models, so this read cannot fault.
		var model string
		if err := tx.Model(&models.ACSDevice{}).Where("id = ?", id).Pluck("data_model", &model).Error; err != nil {
			return "", nil, err
		}
		names = []string{acs.Root(model) + "DeviceInfo.UpTime"}
	}
	payload, err := json.Marshal(map[string][]string{"names": names})
	return kind, payload, err
}

func queueOnce(tx *gorm.DB, id uuid.UUID, kind models.ACSTaskKind, payload []byte, actor uuid.UUID) (*models.ACSTask, error) {
	var pending models.ACSTask
	err := tx.Omit("payload").Where("device_id = ? AND kind = ? AND status IN ?", id, kind,
		[]models.ACSTaskStatus{models.ACSTaskQueued, models.ACSTaskSent}).
		Order("created_at").First(&pending).Error
	if err == nil {
		return &pending, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	task := &models.ACSTask{DeviceID: id, Kind: kind, Status: models.ACSTaskQueued, Payload: payload, CreatedBy: &actor}
	return task, tx.Create(task).Error
}
