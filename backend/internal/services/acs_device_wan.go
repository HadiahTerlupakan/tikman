package services

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/tikman/olt-provisioning/internal/models"
)

const (
	acsAddWANAudit    = "acs_add_wan"
	acsUpdateWANAudit = "acs_update_wan"
	acsDeleteWANAudit = "acs_delete_wan"
)

// AddWAN queues a new connection beside the TR-069 one: ZTE keeps every WAN
// in the WANConnectionDevice that holds it. Bridge always goes in the PPP
// table. shortcut: both tables list PPPoE_Bridged; revisit once tried on the ONT.
func (s *ACSDeviceService) AddWAN(ctx context.Context, id uuid.UUID, w ACSWanSpec, actor uuid.UUID) (*ACSActionResult, error) {
	if err := w.validate(true); err != nil {
		return nil, err
	}
	sum, err := s.summary(id)
	if err != nil {
		return nil, err
	}
	tr := tr069WAN(sum)
	if tr == nil {
		return nil, fmt.Errorf("%w: koneksi TR069 untuk menempatkan koneksi baru", ErrACSTargetMissing)
	}
	lan, err := w.fitDevice(sum)
	if err != nil {
		return nil, err
	}
	ppp := w.Type == wanTypePPPoE || w.Mode == wanModeBridge
	wcd := tr.Path[:strings.LastIndex(tr.Path, "WAN")]
	table := wcd + "WANIPConnection."
	if ppp {
		table = wcd + "WANPPPConnection."
	}
	params, err := s.wanParams(w, ppp, lan, true)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"path": table, "params": params}
	return s.queueTask(ctx, id, models.ACSTaskAddObject, payload, actor, acsAddWANAudit, nil, wanAudit(w))
}

// UpdateWAN queues the leaves of the connection at w.Path that differ from
// the stored tree, so an unchanged field is never rewritten.
func (s *ACSDeviceService) UpdateWAN(ctx context.Context, id uuid.UUID, w ACSWanSpec, actor uuid.UUID) (*ACSActionResult, error) {
	if err := w.validate(false); err != nil {
		return nil, err
	}
	tree, err := s.storedTree(id)
	if err != nil {
		return nil, err
	}
	sum := SummarizeACS(tree)
	cur, err := editableWAN(sum, w.Path)
	if err != nil {
		return nil, err
	}
	if (cur.Kind == "ppp") != (w.Type == wanTypePPPoE) {
		return nil, invalid("tipe koneksi tidak bisa diubah; hapus lalu tambah koneksi baru")
	}
	if cur.Mode != w.Mode {
		return nil, invalid("mode tidak bisa diubah; hapus lalu tambah koneksi baru")
	}
	lan, err := w.fitDevice(sum)
	if err != nil {
		return nil, err
	}
	params, err := s.wanParams(w, cur.Kind == "ppp", lan, false)
	if err != nil {
		return nil, err
	}
	stored := storedLeaves(tree, cur.Path)
	pairVLAN(stored, w.VLANID)
	changed := changedLeaves(params, stored, cur.Path)
	if len(changed) == 0 {
		return nil, invalid("tidak ada yang diubah")
	}
	payload := map[string]any{"params": changed}
	return s.queueTask(ctx, id, models.ACSTaskSet, payload, actor, acsUpdateWANAudit, toAuditMap(cur), wanAudit(w))
}

// DeleteWAN queues the removal of the connection at path.
func (s *ACSDeviceService) DeleteWAN(ctx context.Context, id uuid.UUID, path string, actor uuid.UUID) (*ACSActionResult, error) {
	sum, err := s.summary(id)
	if err != nil {
		return nil, err
	}
	cur, err := editableWAN(sum, path)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"path": cur.Path}
	return s.queueTask(ctx, id, models.ACSTaskDeleteObject, payload, actor, acsDeleteWANAudit, toAuditMap(cur), nil)
}

// editableWAN finds the device's WAN at path, refusing the TR-069 one: losing
// it would cut acsd off from the device.
func editableWAN(sum ACSSummary, path string) (*ACSWan, error) {
	for i := range sum.WAN {
		if sum.WAN[i].Path != path {
			continue
		}
		if sum.WAN[i].TR069 {
			return nil, invalid("koneksi TR069 dipakai ACS dan tidak boleh diubah atau dihapus")
		}
		return &sum.WAN[i], nil
	}
	return nil, fmt.Errorf("%w: koneksi WAN", ErrACSTargetMissing)
}

func (s *ACSDeviceService) wanParams(w ACSWanSpec, ppp bool, lan string, add bool) ([]acsSetParam, error) {
	params := w.leaves(ppp, lan, add)
	if !ppp || w.Mode != wanModeRoute || w.Password == "" {
		return params, nil
	}
	p, err := s.secretParam("Password", w.Password)
	return append(params, p), err
}

// storedLeaves is the object's own leaf values, keyed by their relative name.
func storedLeaves(tree []models.ACSParameter, object string) map[string]string {
	out := map[string]string{}
	for _, p := range tree {
		if leaf, ok := strings.CutPrefix(p.Path, object); ok && !strings.Contains(leaf, ".") {
			out[leaf] = p.Value
		}
	}
	return out
}

// pairVLAN makes a tagged edit that changes the VLAN ID or turns tagging on
// send both leaves: ZTE applies VLANID and VLANEnable as a pair.
func pairVLAN(stored map[string]string, vlan int) {
	if vlan > 0 && (stored[vlanIDLeaf] != strconv.Itoa(vlan) || !isTrue(stored[vlanEnableLeaf])) {
		delete(stored, vlanIDLeaf)
		delete(stored, vlanEnableLeaf)
	}
}

// changedLeaves names each param in full and drops those equal to the stored
// value; a secret is always kept, as only its ciphertext is at hand.
func changedLeaves(params []acsSetParam, stored map[string]string, object string) []acsSetParam {
	out := []acsSetParam{}
	for _, p := range params {
		old, ok := stored[p.Name]
		same := ok && (old == p.Value || (p.Type == xsdTypeBoolean && isTrue(old) == isTrue(p.Value)))
		if p.Secret || !same {
			p.Name = object + p.Name
			out = append(out, p)
		}
	}
	return out
}

// wanAudit is the spec as the audit log keeps it: never the password.
func wanAudit(w ACSWanSpec) map[string]interface{} {
	m := toAuditMap(w)
	delete(m, "password")
	if w.Password != "" {
		m["password_changed"] = true
	}
	return m
}

func toAuditMap(v any) map[string]interface{} {
	raw, _ := json.Marshal(v)
	m := map[string]interface{}{}
	_ = json.Unmarshal(raw, &m)
	return m
}
