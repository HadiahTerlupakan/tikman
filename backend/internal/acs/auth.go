package acs

import (
	"errors"
	"net/http"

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
		if !b.Digest.Verify(c, r.Method, r.URL.RequestURI(), b.Password) {
			return AuthDenied
		}
		return b.admitBootstrap(in, remoteIP(r))
	}
	d, err := b.Store.DeviceByUsername(c.Username)
	if err != nil || d.DeviceKey != DeviceKey(in.DeviceID) || d.State != models.ACSStateActive {
		return AuthDenied
	}
	password, err := b.Store.DevicePassword(d)
	if err != nil || !b.Digest.Verify(c, r.Method, r.URL.RequestURI(), password) {
		return AuthDenied
	}
	return AuthOK
}

func (b *BootstrapAuth) admitBootstrap(in *Inform, ip string) AuthResult {
	d, err := b.Store.DeviceByKey(DeviceKey(in.DeviceID))
	if err != nil && !errors.Is(err, ErrNoDevice) {
		return AuthDenied
	}
	if d != nil && (d.CWMPUsername != "" || d.State == models.ACSStateDisabled) {
		return AuthDenied
	}
	if d != nil && d.State == models.ACSStateActive {
		return AuthOK
	}
	ontID, err := LinkONT(b.Store.DB, in.DeviceID.SerialNumber)
	if err != nil {
		return AuthDenied
	}
	if ontID == nil {
		// Recorded so an admin can see what knocked and approve it.
		_, _, _ = b.Store.UpsertFromInform(in, ip)
		return AuthDenied
	}
	return AuthOK
}
