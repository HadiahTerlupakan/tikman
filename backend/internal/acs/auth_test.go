package acs

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
)

const (
	bootUser = "bootstrap"
	bootPass = "boot-secret"
)

func authServer(t *testing.T, s *Store) *Server {
	t.Helper()
	server := newServer(t, s)
	server.Auth = &BootstrapAuth{Store: s, Digest: server.Digest, Username: bootUser, Password: bootPass}
	server.OnInform = OnInform
	return server
}

func bootstrapCPE(t *testing.T, server *Server) *fakeCPE {
	t.Helper()
	cpe := newFakeCPE(t, server, true)
	cpe.user, cpe.pass = bootUser, bootPass
	return cpe
}

var spvValue = regexp.MustCompile(`<Name>([^<]+)</Name><Value xsi:type="[^"]+">([^<]*)</Value>`)

// rotate runs a bootstrap session for a known serial and returns the values
// the ACS set on the CPE.
func rotate(t *testing.T, s *Store, server *Server) map[string]string {
	t.Helper()
	set := map[string]string{}
	cpe := bootstrapCPE(t, server)
	cpe.script = func(req acsRequest) string {
		if req.Name == "SetParameterValues" {
			for _, m := range spvValue.FindAllStringSubmatch(req.Inner, -1) {
				set[m[1]] = m[2]
			}
		}
		return ""
	}
	sent := cpe.run(t, informXML(testSerial, "0 BOOTSTRAP", "1 BOOT"))
	assert.Equal(t, []string{"SetParameterValues", "GetParameterNames", "GetParameterValues"}, sent)
	return set
}

func statusOfInform(t *testing.T, cpe *fakeCPE, serial string) int {
	t.Helper()
	resp := cpe.post(t, informXML(serial))
	resp.Body.Close()
	return resp.StatusCode
}

func TestBootstrap_KnownSerialRotates(t *testing.T) {
	s := testStore(t)
	addONT(t, s.DB, 1, testSerial)
	set := rotate(t, s, authServer(t, s))

	ms := "InternetGatewayDevice.ManagementServer."
	assert.Equal(t, "300", set[ms+"PeriodicInformInterval"])
	assert.Equal(t, "true", set[ms+"PeriodicInformEnable"])
	assert.Regexp(t, `^acs-`+testSerial, set[ms+"Username"])
	assert.Regexp(t, `^cr-`+testSerial, set[ms+"ConnectionRequestUsername"])
	assert.GreaterOrEqual(t, len(set[ms+"Password"]), 32)
	assert.NotEqual(t, set[ms+"Password"], set[ms+"ConnectionRequestPassword"])

	d, err := s.DeviceByKey("001122-HG6143D-" + testSerial)
	require.NoError(t, err)
	assert.Equal(t, models.ACSStateActive, d.State)
	assert.Equal(t, set[ms+"Username"], d.CWMPUsername)
	pw, err := s.DevicePassword(d)
	require.NoError(t, err)
	assert.Equal(t, set[ms+"Password"], pw)
	cr, err := s.CRPassword(d)
	require.NoError(t, err)
	assert.Equal(t, set[ms+"ConnectionRequestPassword"], cr)

	var task models.ACSTask
	require.NoError(t, s.DB.Where("kind = ?", models.ACSTaskRotateCredentials).First(&task).Error)
	assert.NotContains(t, string(task.Payload), pw, "the queued password is not stored in clear")
}

func TestDeviceCreds_OpenSession(t *testing.T) {
	s := testStore(t)
	addONT(t, s.DB, 1, testSerial)
	server := authServer(t, s)
	set := rotate(t, s, server)

	cpe := newFakeCPE(t, server, true)
	ms := "InternetGatewayDevice.ManagementServer."
	cpe.user, cpe.pass = set[ms+"Username"], set[ms+"Password"]
	assert.Empty(t, cpe.run(t, informXML(testSerial, "2 PERIODIC")))
}

func TestBootstrap_UnknownSerialAdmitted(t *testing.T) {
	s := testStore(t)
	set := rotate(t, s, authServer(t, s))

	d, err := s.DeviceByKey("001122-HG6143D-" + testSerial)
	require.NoError(t, err)
	assert.Equal(t, models.ACSStateActive, d.State, "an ONT whose OLT is not in TikMan yet is still managed")
	assert.Nil(t, d.ONTID)
	assert.Equal(t, set["InternetGatewayDevice.ManagementServer.Username"], d.CWMPUsername)
}

func TestBootstrap_UnknownSerialLinkedOnceONTExists(t *testing.T) {
	s := testStore(t)
	server := authServer(t, s)
	set := rotate(t, s, server)
	addONT(t, s.DB, 1, testSerial)

	cpe := newFakeCPE(t, server, true)
	ms := "InternetGatewayDevice.ManagementServer."
	cpe.user, cpe.pass = set[ms+"Username"], set[ms+"Password"]
	cpe.run(t, informXML(testSerial, "2 PERIODIC"))

	d, err := s.DeviceByKey("001122-HG6143D-" + testSerial)
	require.NoError(t, err)
	assert.NotNil(t, d.ONTID, "the device is linked on its first Inform after the OLT is added")
}

func TestBootstrap_UnlinkedDeviceReadmittedAfterOLTReset(t *testing.T) {
	s := testStore(t)
	server := authServer(t, s)
	old := rotate(t, s, server)
	again := rotate(t, s, server)
	ms := "InternetGatewayDevice.ManagementServer."
	assert.NotEqual(t, old[ms+"Password"], again[ms+"Password"], "a fresh credential is issued")
}

func TestBootstrap_ReadmittedAfterOLTReset(t *testing.T) {
	s := testStore(t)
	addONT(t, s.DB, 1, testSerial)
	server := authServer(t, s)
	old := rotate(t, s, server)

	// The OLT pushes its TR-069 profile again: the CPE is back on bootstrap.
	again := rotate(t, s, server)
	ms := "InternetGatewayDevice.ManagementServer."
	assert.NotEqual(t, old[ms+"Password"], again[ms+"Password"], "a fresh credential is issued")

	stale := newFakeCPE(t, server, true)
	stale.user, stale.pass = old[ms+"Username"], old[ms+"Password"]
	assert.Equal(t, http.StatusUnauthorized, statusOfInform(t, stale, testSerial), "the replaced credential no longer opens a session")
}

func TestRotation_LostResponseStillAdmitsNewCredentials(t *testing.T) {
	s := testStore(t)
	addONT(t, s.DB, 1, testSerial)
	server := authServer(t, s)
	set := map[string]string{}
	cpe := bootstrapCPE(t, server)
	cpe.script = func(req acsRequest) string {
		if req.Name != "SetParameterValues" {
			return ""
		}
		for _, m := range spvValue.FindAllStringSubmatch(req.Inner, -1) {
			set[m[1]] = m[2]
		}
		// Applied, but the answer never reaches the ACS.
		return `<soap:Fault><faultcode>Server</faultcode><faultstring>CWMP fault</faultstring><detail><cwmp:Fault><FaultCode>9001</FaultCode><FaultString>lost</FaultString></cwmp:Fault></detail></soap:Fault>`
	}
	cpe.run(t, informXML(testSerial, "0 BOOTSTRAP"))

	ms := "InternetGatewayDevice.ManagementServer."
	next := newFakeCPE(t, server, true)
	next.user, next.pass = set[ms+"Username"], set[ms+"Password"]
	assert.Equal(t, http.StatusOK, statusOfInform(t, next, testSerial))
	d, err := s.DeviceByKey("001122-HG6143D-" + testSerial)
	require.NoError(t, err)
	assert.Equal(t, set[ms+"Username"], d.CWMPUsername, "the pending credential is promoted on first use")
	assert.Equal(t, models.ACSStateActive, d.State)
}

func TestRotation_ApplyAfterRebootQueuesReboot(t *testing.T) {
	s := testStore(t)
	addONT(t, s.DB, 1, testSerial)
	server := authServer(t, s)
	set := map[string]string{}
	cpe := bootstrapCPE(t, server)
	cpe.script = func(req acsRequest) string {
		if req.Name != "SetParameterValues" {
			return ""
		}
		for _, m := range spvValue.FindAllStringSubmatch(req.Inner, -1) {
			set[m[1]] = m[2]
		}
		return `<cwmp:SetParameterValuesResponse><Status>1</Status></cwmp:SetParameterValuesResponse>`
	}
	sent := cpe.run(t, informXML(testSerial, "0 BOOTSTRAP"))
	assert.Contains(t, sent, "Reboot", "status 1 means the values apply after a reboot")

	d, err := s.DeviceByKey("001122-HG6143D-" + testSerial)
	require.NoError(t, err)
	assert.Empty(t, d.CWMPUsername, "not promoted until the CPE uses it")
	ms := "InternetGatewayDevice.ManagementServer."
	next := newFakeCPE(t, server, true)
	next.user, next.pass = set[ms+"Username"], set[ms+"Password"]
	assert.Equal(t, http.StatusOK, statusOfInform(t, next, testSerial))
}

func TestBootstrap_WrongPassword(t *testing.T) {
	s := testStore(t)
	addONT(t, s.DB, 1, testSerial)
	cpe := bootstrapCPE(t, authServer(t, s))
	cpe.pass = "guess"
	assert.Equal(t, http.StatusUnauthorized, statusOfInform(t, cpe, testSerial))
}

func TestBootstrap_DisabledDevice(t *testing.T) {
	s := testStore(t)
	addONT(t, s.DB, 1, testSerial)
	d, _, err := s.UpsertFromInform(hsgqInform(), "127.0.0.1")
	require.NoError(t, err)
	require.NoError(t, s.DB.Model(d).Update("state", models.ACSStateDisabled).Error)
	assert.Equal(t, http.StatusUnauthorized, statusOfInform(t, bootstrapCPE(t, authServer(t, s)), testSerial))
}

func TestDeviceCreds_WrongDeviceKey(t *testing.T) {
	s := testStore(t)
	addONT(t, s.DB, 1, testSerial)
	addONT(t, s.DB, 2, "HSGQ87654321")
	server := authServer(t, s)
	set := rotate(t, s, server)

	cpe := newFakeCPE(t, server, true)
	ms := "InternetGatewayDevice.ManagementServer."
	cpe.user, cpe.pass = set[ms+"Username"], set[ms+"Password"]
	assert.Equal(t, http.StatusUnauthorized, statusOfInform(t, cpe, "HSGQ87654321"))
}

func TestNoAuthorizationIsChallenged(t *testing.T) {
	s := testStore(t)
	cpe := newFakeCPE(t, authServer(t, s), true)
	resp := cpe.post(t, informXML(testSerial))
	resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("WWW-Authenticate"), "Digest ")
}

func TestOnInform_RefreshOnBoot(t *testing.T) {
	s := testStore(t)
	d, _, err := s.UpsertFromInform(hsgqInform("1 BOOT"), "127.0.0.1")
	require.NoError(t, err)
	require.NoError(t, s.SetCredentials(d.ID, "acs-x", "p", "cr-x", "q"))
	d, _ = s.DeviceByID(d.ID)

	in := hsgqInform("1 BOOT")
	require.NoError(t, OnInform(s, d, in))
	require.NoError(t, OnInform(s, d, in))
	var kinds []string
	s.DB.Model(&models.ACSTask{}).Pluck("kind", &kinds)
	assert.Equal(t, []string{string(models.ACSTaskRefresh)}, kinds, "one refresh, no rotation for a rotated device")
}

func TestOnInform_PeriodicWithParamsDoesNothing(t *testing.T) {
	s := testStore(t)
	d, _, err := s.UpsertFromInform(hsgqInform(), "127.0.0.1")
	require.NoError(t, err)
	require.NoError(t, s.SetCredentials(d.ID, "acs-x", "p", "cr-x", "q"))
	require.NoError(t, s.SaveValues(d.ID, []ParamValue{{Name: "InternetGatewayDevice.DeviceInfo.UpTime", Value: "5"}}), "a refresh has run before")
	d, _ = s.DeviceByID(d.ID)
	require.NoError(t, OnInform(s, d, hsgqInform("2 PERIODIC")))
	var n int64
	s.DB.Model(&models.ACSTask{}).Count(&n)
	assert.Zero(t, n)
}

func TestManagementPaths(t *testing.T) {
	user, _, _, _, _, interval := ManagementPaths("tr181")
	assert.Equal(t, "Device.ManagementServer.Username", user)
	assert.Equal(t, "Device.ManagementServer.PeriodicInformInterval", interval)
}

func TestOnInform_NeverRefreshedGetsRefresh(t *testing.T) {
	s := testStore(t)
	d, _, err := s.UpsertFromInform(hsgqInform(), "127.0.0.1")
	require.NoError(t, err)
	require.NoError(t, s.SetCredentials(d.ID, "acs-x", "p", "cr-x", "q"))
	d, _ = s.DeviceByID(d.ID)
	require.NoError(t, OnInform(s, d, hsgqInform("2 PERIODIC")))
	queued, err := s.HasQueued(d.ID, models.ACSTaskRefresh)
	require.NoError(t, err)
	assert.True(t, queued, "only the Inform's own parameters are stored")
}

func TestBootstrap_SecondDeviceForSameONTRefused(t *testing.T) {
	s := testStore(t)
	addONT(t, s.DB, 1, testSerial)
	server := authServer(t, s)
	rotate(t, s, server)

	impostor := bootstrapCPE(t, server)
	other := strings.Replace(informXML(testSerial), "<OUI>001122</OUI>", "<OUI>FFFFFF</OUI>", 1)
	resp := impostor.post(t, other)
	resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode, "the ONT already has a device")
}

func TestRefusalsDoNotBanTheNAT(t *testing.T) {
	s := testStore(t)
	addONT(t, s.DB, 1, testSerial)
	server := authServer(t, s)
	server.Limiter = NewAuthLimiter(3, time.Minute, time.Minute)
	rotate(t, s, server)
	for i := 0; i < 5; i++ {
		impostor := bootstrapCPE(t, server)
		other := strings.Replace(informXML(testSerial), "<OUI>001122</OUI>", "<OUI>FFFF0"+strconv.Itoa(i)+"</OUI>", 1)
		resp := impostor.post(t, other)
		resp.Body.Close()
		require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	}
	assert.False(t, server.Limiter.Blocked("127.0.0.1"), "a CPE with the right secret is not a password guess")
}

func TestWrongPasswordCountsTowardsBan(t *testing.T) {
	s := testStore(t)
	addONT(t, s.DB, 1, testSerial)
	server := authServer(t, s)
	server.Limiter = NewAuthLimiter(3, time.Minute, time.Minute)
	for i := 0; i < 3; i++ {
		cpe := bootstrapCPE(t, server)
		cpe.pass = "guess"
		statusOfInform(t, cpe, testSerial)
	}
	assert.True(t, server.Limiter.Blocked("127.0.0.1"))
}

func TestReusedNonceCountIsRechallenged(t *testing.T) {
	s := testStore(t)
	addONT(t, s.DB, 1, testSerial)
	server := authServer(t, s)
	server.Limiter = NewAuthLimiter(1, time.Minute, time.Minute)
	cpe := newFakeCPE(t, server, true)
	resp := cpe.send(t, informXML(testSerial), "")
	resp.Body.Close()
	authz := digestHeader(resp.Header.Get("WWW-Authenticate"), bootUser, bootPass)
	resp = cpe.send(t, informXML(testSerial), authz)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	other := newFakeCPE(t, server, true)
	resp = other.send(t, informXML(testSerial), authz)
	resp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("WWW-Authenticate"), "Digest ", "a cached nonce gets a fresh challenge")
	assert.False(t, server.Limiter.Blocked("127.0.0.1"))
}

func TestBootstrap_RefusalLeavesExistingDeviceUntouched(t *testing.T) {
	s := testStore(t)
	addONT(t, s.DB, 1, testSerial)
	other := addONT(t, s.DB, 2, "HSGQ"+"99999999")
	server := authServer(t, s)
	rotate(t, s, server)
	const crURL = "http://10.12.8.20:7547/cr"
	key := "001122-HG6143D-" + testSerial
	// Linked to another ONT than its serial names: a bootstrap must not reset it.
	require.NoError(t, s.DB.Model(&models.ACSDevice{}).Where("device_key = ?", key).Updates(map[string]any{"cr_url": crURL, "ont_id": other}).Error)

	assert.Equal(t, http.StatusUnauthorized, statusOfInform(t, bootstrapCPE(t, server), testSerial))
	d, err := s.DeviceByKey(key)
	require.NoError(t, err)
	assert.Equal(t, crURL, d.CRURL, "a refused bootstrap Inform must not repoint the Connection Request")
	assert.NotEmpty(t, d.CWMPUsername, "nor reset its credential")
}

func TestBootstrap_RefusedClaimantDoesNotLockOutOwner(t *testing.T) {
	s := testStore(t)
	addONT(t, s.DB, 1, testSerial)
	server := authServer(t, s)
	rotate(t, s, server)

	impostor := bootstrapCPE(t, server)
	resp := impostor.post(t, strings.Replace(informXML(testSerial), "<OUI>001122</OUI>", "<OUI>FFFFFF</OUI>", 1))
	resp.Body.Close()
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	d, err := s.DeviceByKey("FFFFFF-HG6143D-" + testSerial)
	require.NoError(t, err)
	assert.Nil(t, d.ONTID, "a refused claimant is recorded without the ONT")

	rotate(t, s, server) // the owner comes back on bootstrap after an OLT re-push
}

func TestLink_SuffixDoesNotTakeAHeldONT(t *testing.T) {
	s := testStore(t)
	addONT(t, s.DB, 1, testSerial)
	server := authServer(t, s)
	rotate(t, s, server)

	assert.Equal(t, http.StatusOK, statusOfInform(t, bootstrapCPE(t, server), "12345678"))
	d, err := s.DeviceByKey("001122-HG6143D-12345678")
	require.NoError(t, err)
	assert.Nil(t, d.ONTID, "the ONT already belongs to the device with its exact serial")
}
