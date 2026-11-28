package acs

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/tikman/olt-provisioning/internal/models"
)

// BootstrapAuth admits a CPE with the shared bootstrap credential only until
// it has its own, and only when it is one of ours: its serial is an ONT
// TikMan knows, or an admin has approved it. After that only its own
// credential, for its own DeviceKey, opens a session.
type BootstrapAuth struct {
	Store              *Store
	Digest             *DigestServer
	Username, Password string
}

// Authenticate implements Authenticator.
func (b *BootstrapAuth) Authenticate(r *http.Request, in *Inform) AuthResult {
	c, ok := ParseDigest(r.Header.Get("Authorization"))
	if !ok || !b.Digest.Known(c.Nonce) {
		return AuthChallenge
	}
	if c.Username == b.Username {
		if res := b.check(r, c, b.Password); res != AuthOK {
			return res
		}
		return b.admitBootstrap(in, remoteIP(r))
	}
	return b.admitDevice(r, c, in)
}

// check verifies the digest against password; a stale nonce count earns a
// new challenge, not a strike against the address.
func (b *BootstrapAuth) check(r *http.Request, c DigestCreds, password string) AuthResult {
	switch b.Digest.Check(c, r.Method, r.URL.RequestURI(), password) {
	case DigestOK:
		return AuthOK
	case DigestStale:
		return AuthChallenge
	}
	return AuthDenied
}

// admitDevice admits a CPE informing with its own credential, current or
// pending; the first use of a pending one makes it current.
func (b *BootstrapAuth) admitDevice(r *http.Request, c DigestCreds, in *Inform) AuthResult {
	d, err := b.Store.DeviceByUsername(c.Username)
	if err != nil {
		return AuthDenied
	}
	pending := c.Username != d.CWMPUsername
	password, err := b.Store.DevicePassword(d)
	if pending {
		password, err = b.Store.PendingPassword(d)
	}
	if err != nil {
		return AuthDenied
	}
	if res := b.check(r, c, password); res != AuthOK {
		return res
	}
	if d.DeviceKey != DeviceKey(in.DeviceID) || d.State == models.ACSStateDisabled || (!pending && d.State != models.ACSStateActive) {
		return AuthRefused
	}
	if !pending {
		return AuthOK
	}
	if b.Store.PromotePending(d.ID) != nil || b.Store.CancelQueued(d.ID, models.ACSTaskRotateCredentials) != nil {
		return AuthRefused
	}
	return AuthOK
}

func (b *BootstrapAuth) admitBootstrap(in *Inform, ip string) AuthResult {
	d, err := b.Store.DeviceByKey(DeviceKey(in.DeviceID))
	if err != nil && !errors.Is(err, ErrNoDevice) {
		return AuthRefused
	}
	if d != nil && d.State == models.ACSStateDisabled {
		return AuthRefused
	}
	hasCreds := d != nil && (d.CWMPUsername != "" || d.PendingUsername != "")
	if d != nil && !hasCreds && d.State == models.ACSStateActive {
		return AuthOK
	}
	// Only an exact serial admits, and only for an ONT no other device has
	// claimed: a CPE holding the bootstrap secret cannot take over an ONT by
	// presenting its serial under another OUI or product class.
	ontID, err := ExactONT(b.Store.DB, in.DeviceID.SerialNumber)
	if err != nil {
		return AuthRefused
	}
	if ontID == nil || b.ontClaimed(*ontID, DeviceKey(in.DeviceID)) {
		// Only a new CPE is recorded, for an admin to see and approve: an Inform
		// that proved only the shared secret never rewrites a known device.
		if d == nil {
			_, _, _ = b.Store.UpsertFromInform(in, ip)
		}
		return AuthRefused
	}
	if !hasCreds {
		return AuthOK
	}
	// Back on bootstrap after having its own credential: the OLT pushed its
	// TR-069 profile again, or the CPE was reset. Same device, same ONT, so
	// it gets a new credential instead of being locked out for good.
	if d.ONTID == nil || *d.ONTID != *ontID || b.Store.ResetCredentials(d.ID) != nil {
		return AuthRefused
	}
	return AuthOK
}

func (b *BootstrapAuth) ontClaimed(ontID uuid.UUID, key string) bool {
	var n int64
	err := b.Store.DB.Model(&models.ACSDevice{}).Where("ont_id = ? AND device_key <> ?", ontID, key).Count(&n).Error
	return err != nil || n > 0
}
