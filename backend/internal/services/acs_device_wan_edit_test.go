package services

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
	"gorm.io/gorm"
)

const ip2 = ipTable + "2."

// seedZTE seeds the F609 tree with kv applied over it: a path it already has
// takes the new value, any other is added.
func seedZTE(t *testing.T, db *gorm.DB, kv ...string) *models.ACSDevice {
	t.Helper()
	ps := zteF609Params()
	for _, o := range acsParams(kv...) {
		found := false
		for i := range ps {
			if ps[i].Path == o.Path {
				ps[i].Value, found = o.Value, true
			}
		}
		if !found {
			ps = append(ps, o)
		}
	}
	d := seedACSDevice(t, db, "TEST00000041", time.Minute, models.ACSStateActive)
	seedACSParams(t, db, d.ID, ps)
	return d
}

// seedF670 adds the F670's second management WAN, named TR069 on VLAN 100,
// beside the VoIP_TR069 one on VLAN 1012.
func seedF670(t *testing.T, db *gorm.DB) *models.ACSDevice {
	return seedZTE(t, db, ip2+"Name", "TR069", ip2+"X_ZTE-COM_VLANID", "100", ip2+"X_ZTE-COM_VLANEnable", "1",
		ip2+"X_ZTE-COM_ServiceList", "TR069")
}

func TestWAN_EveryTR069VLANRefused(t *testing.T) {
	for _, vlan := range []int{100, 1012} {
		svc, db, _ := newACSTestService(t)
		d := seedF670(t, db)
		add := pppoeRoute()
		add.VLANID = vlan
		_, err := svc.AddWAN(context.Background(), d.ID, add, uuid.New())
		assert.ErrorIs(t, err, ErrACSInvalidChange, vlan)
		edit := ppp2Spec()
		edit.VLANID = vlan
		_, err = svc.UpdateWAN(context.Background(), d.ID, edit, uuid.New())
		assert.ErrorIs(t, err, ErrACSInvalidChange, vlan)
		assert.Empty(t, acsTasks(t, db, d.ID))
	}
}

func TestAddWAN_F670PlacedInTR069Device(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF670(t, db)
	_, err := svc.AddWAN(context.Background(), d.ID, pppoeRoute(), uuid.New())
	require.NoError(t, err)
	path, _ := wanTask(t, db, d.ID, models.ACSTaskAddObject)
	assert.Equal(t, pppTable, path)
}

func TestWAN_NameWithTR069Refused(t *testing.T) {
	for _, name := range []string{"TR069", "my_tr069_2", "Tr069x"} {
		svc, db, _ := newACSTestService(t)
		d := seedF609(t, db, models.ACSStateActive)
		add := pppoeRoute()
		add.Name = name
		_, err := svc.AddWAN(context.Background(), d.ID, add, uuid.New())
		assert.ErrorIs(t, err, ErrACSInvalidChange, name)
		edit := ppp2Spec()
		edit.Name = name
		_, err = svc.UpdateWAN(context.Background(), d.ID, edit, uuid.New())
		assert.ErrorIs(t, err, ErrACSInvalidChange, name)
		assert.Empty(t, acsTasks(t, db, d.ID))
	}
}

func TestAddWAN_NoDNSSendsNoDNSLeaf(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)
	spec := pppoeRoute()
	spec.DNS = nil
	_, err := svc.AddWAN(context.Background(), d.ID, spec, uuid.New())
	require.NoError(t, err)
	_, ps := wanTask(t, db, d.ID, models.ACSTaskAddObject)
	assert.NotContains(t, ps, "DNSServers")
	assert.NotContains(t, ps, "DNSOverrideAllowed")
}

func TestUpdateWAN_DNS(t *testing.T) {
	prio := uintLeaf(ppp2+"X_ZTE-COM_8021P", "3")
	for name, c := range map[string]struct {
		dns  []string
		want map[string]setParam
	}{
		"stored echoed": {[]string{"9.9.9.9"}, byName(prio)},
		"new":           {[]string{"1.1.1.1"}, byName(prio, strLeaf(ppp2+"DNSServers", "1.1.1.1"))},
		"empty":         {nil, byName(prio)},
	} {
		t.Run(name, func(t *testing.T) {
			svc, db, _ := newACSTestService(t)
			d := seedZTE(t, db, ppp2+"DNSServers", "9.9.9.9", ppp2+"DNSOverrideAllowed", "1", ppp2+"DNSEnabled", "0")
			spec := ppp2Spec()
			spec.Priority, spec.DNS = 3, c.dns
			_, err := svc.UpdateWAN(context.Background(), d.ID, spec, uuid.New())
			require.NoError(t, err)
			_, ps := wanTask(t, db, d.ID, models.ACSTaskSet)
			assert.Equal(t, c.want, ps)
		})
	}
}

func TestUpdateWAN_VLANOnlyLeavesAddTimeConstants(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedZTE(t, db, ppp2+"X_ZTE-COM_IPMode", "IPv4&IPv6", ppp2+"ConnectionTrigger", "OnDemand")
	spec := ppp2Spec()
	spec.VLANID = 218
	_, err := svc.UpdateWAN(context.Background(), d.ID, spec, uuid.New())
	require.NoError(t, err)
	_, ps := wanTask(t, db, d.ID, models.ACSTaskSet)
	assert.Equal(t, byName(uintLeaf(ppp2+"X_ZTE-COM_VLANID", "218"), boolLeaf(ppp2+"X_ZTE-COM_VLANEnable", "1")), ps)
}

func TestUpdateWAN_UntaggedSendsOnlyVLANEnable(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedF609(t, db, models.ACSStateActive)
	spec := ppp2Spec()
	spec.VLANID = 0
	_, err := svc.UpdateWAN(context.Background(), d.ID, spec, uuid.New())
	require.NoError(t, err)
	_, ps := wanTask(t, db, d.ID, models.ACSTaskSet)
	assert.Equal(t, byName(boolLeaf(ppp2+"X_ZTE-COM_VLANEnable", "0")), ps)
}

func TestUpdateWAN_ModeChangeRefused(t *testing.T) {
	for name, c := range map[string]struct{ stored, mode string }{
		"route to bridge": {"IP_Routed", "bridge"},
		"bridge to route": {"IP_Bridged", "route"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, db, _ := newACSTestService(t)
			d := seedZTE(t, db, ppp2+"ConnectionType", c.stored)
			spec := ppp2Spec()
			spec.Mode = c.mode
			_, err := svc.UpdateWAN(context.Background(), d.ID, spec, uuid.New())
			require.ErrorIs(t, err, ErrACSInvalidChange)
			assert.Contains(t, err.Error(), "mode tidak bisa diubah; hapus lalu tambah koneksi baru")
			assert.Empty(t, acsTasks(t, db, d.ID))
		})
	}
}

func TestUpdateWAN_IPBridgedKeepsConnectionType(t *testing.T) {
	svc, db, _ := newACSTestService(t)
	d := seedZTE(t, db, ppp2+"ConnectionType", "IP_Bridged", ppp2+"NATEnabled", "0")
	spec := ppp2Spec()
	spec.Mode, spec.NAT, spec.VLANID = "bridge", false, 218
	_, err := svc.UpdateWAN(context.Background(), d.ID, spec, uuid.New())
	require.NoError(t, err)
	_, ps := wanTask(t, db, d.ID, models.ACSTaskSet)
	assert.Equal(t, byName(uintLeaf(ppp2+"X_ZTE-COM_VLANID", "218"), boolLeaf(ppp2+"X_ZTE-COM_VLANEnable", "1")), ps)
}
