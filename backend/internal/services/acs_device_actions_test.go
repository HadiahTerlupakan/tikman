package services

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
	"gorm.io/gorm"
)

func acsTasks(t *testing.T, db *gorm.DB, id uuid.UUID) []models.ACSTask {
	var tasks []models.ACSTask
	require.NoError(t, db.Where("device_id = ?", id).Find(&tasks).Error)
	return tasks
}

func acsAudits(t *testing.T, db *gorm.DB) []models.AuditLog {
	var logs []models.AuditLog
	require.NoError(t, db.Find(&logs).Error)
	return logs
}

func TestAct_RefreshQueuesAndWakes(t *testing.T) {
	svc, db, w := newACSTestService(t)
	d := seedACSDevice(t, db, "TEST00000010", time.Minute, models.ACSStateActive)
	actor := uuid.New()

	res, err := svc.Act(context.Background(), d.ID, ACSActionRefresh, actor)
	require.NoError(t, err)
	assert.True(t, res.Woken)
	require.NotNil(t, res.Task)

	tasks := acsTasks(t, db, d.ID)
	require.Len(t, tasks, 1)
	assert.Equal(t, models.ACSTaskRefresh, tasks[0].Kind)
	assert.Equal(t, models.ACSTaskQueued, tasks[0].Status)
	assert.Equal(t, tasks[0].ID, res.Task.ID)
	require.NotNil(t, tasks[0].CreatedBy)
	assert.Equal(t, actor, *tasks[0].CreatedBy)
	assert.Equal(t, []uuid.UUID{d.ID}, w.ids)

	logs := acsAudits(t, db)
	require.Len(t, logs, 1)
	assert.Equal(t, "acs_refresh", logs[0].Action)
	assert.Equal(t, "acs_device", logs[0].ResourceType)
	assert.Equal(t, d.ID, *logs[0].ResourceID)
}

func getNames(t *testing.T, task models.ACSTask) []string {
	t.Helper()
	var p struct {
		Names []string `json:"names"`
	}
	require.NoError(t, json.Unmarshal(task.Payload, &p))
	return p.Names
}

// A summon reads only the subtrees the page shows, and only those the stored
// tree has: a GetParameterValues of a missing path faults the whole task.
func TestAct_SummonQueuesLightReadOfExistingSubtrees(t *testing.T) {
	svc, db, w := newACSTestService(t)
	d := seedACSDevice(t, db, "TEST00000011", time.Minute, models.ACSStateActive)
	var params []models.ACSParameter
	for _, p := range zteF609Params() {
		if !strings.Contains(p.Path, ".Hosts.") {
			params = append(params, p)
		}
	}
	seedACSParams(t, db, d.ID, params)

	res, err := svc.Act(context.Background(), d.ID, ACSActionSummon, uuid.New())
	require.NoError(t, err)
	assert.True(t, res.Woken)
	require.NotNil(t, res.Task)
	tasks := acsTasks(t, db, d.ID)
	require.Len(t, tasks, 1)
	assert.Equal(t, models.ACSTaskGet, tasks[0].Kind)
	assert.Equal(t, res.Task.ID, tasks[0].ID)
	assert.Equal(t, []string{
		"InternetGatewayDevice.DeviceInfo.UpTime",
		"InternetGatewayDevice.WANDevice.",
		"InternetGatewayDevice.LANDevice.1.WLANConfiguration.",
		"InternetGatewayDevice.LANDevice.1.LANEthernetInterfaceConfig.",
	}, getNames(t, tasks[0]))
	assert.Len(t, w.ids, 1)
	logs := acsAudits(t, db)
	require.Len(t, logs, 1)
	assert.Equal(t, "acs_summon", logs[0].Action)
}

// Summon is open to viewers, and a full refresh is not: on a device with no
// stored tree it reads only the uptime every data model has.
func TestAct_SummonWithoutStoredTreeReadsUpTimeOnly(t *testing.T) {
	for model, name := range map[string]string{
		"":      "InternetGatewayDevice.DeviceInfo.UpTime",
		"tr098": "InternetGatewayDevice.DeviceInfo.UpTime",
		"tr181": "Device.DeviceInfo.UpTime",
	} {
		t.Run(model, func(t *testing.T) {
			svc, db, _ := newACSTestService(t)
			d := seedACSDevice(t, db, "TEST00000017", time.Minute, models.ACSStateActive)
			require.NoError(t, db.Model(d).Update("data_model", model).Error)

			res, err := svc.Act(context.Background(), d.ID, ACSActionSummon, uuid.New())
			require.NoError(t, err)
			require.NotNil(t, res.Task)
			tasks := acsTasks(t, db, d.ID)
			require.Len(t, tasks, 1)
			assert.Equal(t, models.ACSTaskGet, tasks[0].Kind)
			assert.JSONEq(t, `{"names":["`+name+`"]}`, string(tasks[0].Payload))
		})
	}
}

func TestAct_DoubleSummonReturnsSameTask(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)

	first, err := svc.Act(context.Background(), d.ID, ACSActionSummon, uuid.New())
	require.NoError(t, err)
	second, err := svc.Act(context.Background(), d.ID, ACSActionSummon, uuid.New())
	require.NoError(t, err)
	assert.Len(t, acsTasks(t, db, d.ID), 1)
	assert.Equal(t, first.Task.ID, second.Task.ID)
}

func TestAct_SummonQuarantinedRefused(t *testing.T) {
	svc, db, w := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateQuarantined)

	_, err := svc.Act(context.Background(), d.ID, ACSActionSummon, uuid.New())
	assert.ErrorIs(t, err, ErrACSDeviceNotActive)
	assert.Empty(t, acsTasks(t, db, d.ID))
	assert.Empty(t, w.ids)
}

func TestAct_SummonWakeFailureStillQueues(t *testing.T) {
	svc, db, w := newACSTestService(t)
	w.err = errors.New("redis: connection refused")
	d := seedF609(t, db, models.ACSStateActive)

	res, err := svc.Act(context.Background(), d.ID, ACSActionSummon, uuid.New())
	require.NoError(t, err)
	assert.False(t, res.Woken)
	require.NotNil(t, res.Task)
	assert.Equal(t, models.ACSTaskGet, res.Task.Kind)
	assert.Len(t, acsTasks(t, db, d.ID), 1)
}

func TestAct_DuplicateRebootReturnsQueuedTask(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedACSDevice(t, db, "TEST00000012", time.Minute, models.ACSStateActive)

	first, err := svc.Act(context.Background(), d.ID, ACSActionReboot, uuid.New())
	require.NoError(t, err)
	second, err := svc.Act(context.Background(), d.ID, ACSActionReboot, uuid.New())
	require.NoError(t, err)

	tasks := acsTasks(t, db, d.ID)
	require.Len(t, tasks, 1)
	assert.Equal(t, models.ACSTaskReboot, tasks[0].Kind)
	assert.Equal(t, tasks[0].ID, first.Task.ID)
	assert.Equal(t, tasks[0].ID, second.Task.ID)
}

// A reboot acsd has already sent is still in flight: a second click while the
// CPE reboots must not drop the customer twice.
func TestAct_RebootAlreadySentIsNotQueuedAgain(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedACSDevice(t, db, "TEST00000016", time.Minute, models.ACSStateActive)
	sent := models.ACSTask{DeviceID: d.ID, Kind: models.ACSTaskReboot, Status: models.ACSTaskSent}
	require.NoError(t, db.Create(&sent).Error)

	res, err := svc.Act(context.Background(), d.ID, ACSActionReboot, uuid.New())
	require.NoError(t, err)
	assert.Equal(t, sent.ID, res.Task.ID)
	assert.Len(t, acsTasks(t, db, d.ID), 1)
}

func TestAct_WakeFailureStillQueues(t *testing.T) {
	svc, db, w := newACSTestService(t)
	w.err = errors.New("redis: connection refused")
	d := seedACSDevice(t, db, "TEST00000013", time.Minute, models.ACSStateActive)

	res, err := svc.Act(context.Background(), d.ID, ACSActionReboot, uuid.New())
	require.NoError(t, err)
	assert.False(t, res.Woken)
	require.NotNil(t, res.Task)
	assert.Len(t, acsTasks(t, db, d.ID), 1)
}

func TestAct_QuarantinedDeviceRefused(t *testing.T) {
	for _, state := range []models.ACSDeviceState{models.ACSStateQuarantined, models.ACSStateDisabled} {
		t.Run(string(state), func(t *testing.T) {
			svc, db, w := newACSTestService(t)
			d := seedACSDevice(t, db, "TEST00000014", time.Minute, state)

			_, err := svc.Act(context.Background(), d.ID, ACSActionReboot, uuid.New())
			assert.ErrorIs(t, err, ErrACSDeviceNotActive)
			assert.Empty(t, acsTasks(t, db, d.ID))
			assert.Empty(t, w.ids)
		})
	}
}

func TestAct_UnknownAction(t *testing.T) {
	svc, db, w := newACSTestService(t)
	d := seedACSDevice(t, db, "TEST00000015", time.Minute, models.ACSStateActive)

	_, err := svc.Act(context.Background(), d.ID, ACSAction("factory_reset"), uuid.New())
	assert.ErrorIs(t, err, ErrACSUnknownAction)
	assert.Empty(t, acsTasks(t, db, d.ID))
	assert.Empty(t, w.ids)
}

func TestAct_UnknownDeviceIsNotFound(t *testing.T) {
	svc, _, _ := newACSTestService(t)
	_, err := svc.Act(context.Background(), uuid.New(), ACSActionSummon, uuid.New())
	assert.ErrorIs(t, err, ErrACSDeviceNotFound)
}
