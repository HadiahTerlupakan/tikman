package acs

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
)

const (
	testSerial     = "HSGQ12345678"
	minuteForTests = time.Minute
)

func deviceWithTask(t *testing.T, s *Store, kind models.ACSTaskKind, payload any) *models.ACSDevice {
	t.Helper()
	d, _, err := s.UpsertFromInform(hsgqInform(), "127.0.0.1")
	require.NoError(t, err)
	require.NoError(t, s.Enqueue(d.ID, kind, payload))
	return d
}

func taskOf(t *testing.T, s *Store, deviceID any) models.ACSTask {
	t.Helper()
	var task models.ACSTask
	require.NoError(t, s.DB.Where("device_id = ?", deviceID).First(&task).Error)
	return task
}

func TestSession_InformOnly(t *testing.T) {
	s := testStore(t)
	cpe := newFakeCPE(t, newServer(t, s), true)
	sent := cpe.run(t, informXML(testSerial, "2 PERIODIC"))
	assert.Empty(t, sent)
	d, err := s.DeviceByKey("001122-HG6143D-" + testSerial)
	require.NoError(t, err)
	assert.Equal(t, "http://127.0.0.1:1/cr", d.CRURL)
}

func TestSession_RefreshTask(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskRefresh, nil)
	var asked []string
	cpe := newFakeCPE(t, newServer(t, s), true)
	cpe.script = func(req acsRequest) string {
		asked = append(asked, req.Inner)
		return ""
	}
	sent := cpe.run(t, informXML(testSerial, "2 PERIODIC"))
	assert.Equal(t, []string{"GetParameterNames", "GetParameterValues"}, sent)
	assert.Contains(t, asked[0], "<ParameterPath>InternetGatewayDevice.</ParameterPath>")
	assert.Contains(t, asked[1], "<string>InternetGatewayDevice.</string>")

	var ssid models.ACSParameter
	require.NoError(t, s.DB.First(&ssid, "device_id = ? AND path = ?", d.ID, "InternetGatewayDevice.LANDevice.1.WLANConfiguration.1.SSID").Error)
	assert.Equal(t, "SBL", ssid.Value)
	require.NotNil(t, ssid.Writable)
	assert.True(t, *ssid.Writable)
	assert.Equal(t, models.ACSTaskDone, taskOf(t, s, d.ID).Status)
}

func TestSession_EveryTaskKind(t *testing.T) {
	cases := []struct {
		kind    models.ACSTaskKind
		payload any
		rpc     string
		inner   string
	}{
		{models.ACSTaskGet, map[string]any{"names": []string{"InternetGatewayDevice.DeviceInfo."}}, "GetParameterValues", "<string>InternetGatewayDevice.DeviceInfo.</string>"},
		{models.ACSTaskSet, map[string]any{"params": []map[string]string{{"name": "InternetGatewayDevice.X", "value": "1", "type": "xsd:boolean"}}}, "SetParameterValues", `<Value xsi:type="xsd:boolean">1</Value>`},
		{models.ACSTaskAddObject, map[string]any{"path": "InternetGatewayDevice.WANDevice.1.WANConnectionDevice."}, "AddObject", "<ObjectName>InternetGatewayDevice.WANDevice.1.WANConnectionDevice.</ObjectName>"},
		{models.ACSTaskDeleteObject, map[string]any{"path": "InternetGatewayDevice.WANDevice.1.WANConnectionDevice.3."}, "DeleteObject", "<ObjectName>InternetGatewayDevice.WANDevice.1.WANConnectionDevice.3.</ObjectName>"},
		{models.ACSTaskReboot, nil, "Reboot", "<CommandKey>"},
		{models.ACSTaskFactoryReset, nil, "FactoryReset", ""},
	}
	for _, c := range cases {
		t.Run(string(c.kind), func(t *testing.T) {
			s := testStore(t)
			d := deviceWithTask(t, s, c.kind, c.payload)
			var inner string
			cpe := newFakeCPE(t, newServer(t, s), true)
			cpe.script = func(req acsRequest) string { inner = req.Inner; return "" }
			assert.Equal(t, []string{c.rpc}, cpe.run(t, informXML(testSerial)))
			assert.Contains(t, inner, c.inner)
			assert.Equal(t, models.ACSTaskDone, taskOf(t, s, d.ID).Status)
		})
	}
}

func TestSession_NoCookieSameConnection(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskReboot, nil)
	cpe := newFakeCPE(t, newServer(t, s), false)
	assert.Equal(t, []string{"Reboot"}, cpe.run(t, informXML(testSerial)))
	assert.Equal(t, models.ACSTaskDone, taskOf(t, s, d.ID).Status)
}

func TestSession_FaultNoRetry(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskSet, map[string]any{"params": []map[string]string{{"name": "InternetGatewayDevice.X.Y", "value": "1"}}})
	cpe := newFakeCPE(t, newServer(t, s), true)
	cpe.script = func(acsRequest) string {
		return `<soap:Fault><faultcode>Client</faultcode><faultstring>CWMP fault</faultstring><detail><cwmp:Fault><FaultCode>9005</FaultCode><FaultString>Invalid parameter name</FaultString></cwmp:Fault></detail></soap:Fault>`
	}
	assert.Equal(t, []string{"SetParameterValues"}, cpe.run(t, informXML(testSerial)))
	task := taskOf(t, s, d.ID)
	assert.Equal(t, models.ACSTaskFailed, task.Status)
	assert.Equal(t, "9005", task.FaultCode)
}

func TestSession_FaultRetries(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskReboot, nil)
	cpe := newFakeCPE(t, newServer(t, s), true)
	cpe.script = func(acsRequest) string {
		return `<soap:Fault><faultcode>Server</faultcode><faultstring>CWMP fault</faultstring><detail><cwmp:Fault><FaultCode>9001</FaultCode><FaultString>Request denied</FaultString></cwmp:Fault></detail></soap:Fault>`
	}
	assert.Equal(t, []string{"Reboot"}, cpe.run(t, informXML(testSerial)), "a retried task waits for the next session")
	task := taskOf(t, s, d.ID)
	assert.Equal(t, models.ACSTaskQueued, task.Status)
	assert.Equal(t, 1, task.Attempts)
}

func TestSession_WrongResponseType(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskGet, map[string]any{"names": []string{"InternetGatewayDevice."}})
	cpe := newFakeCPE(t, newServer(t, s), true)
	cpe.script = func(acsRequest) string { return `<cwmp:RebootResponse/>` }
	assert.Equal(t, []string{"GetParameterValues"}, cpe.run(t, informXML(testSerial)))
	task := taskOf(t, s, d.ID)
	assert.Equal(t, models.ACSTaskQueued, task.Status)
	assert.Equal(t, 1, task.Attempts)
}

func TestSession_BadPayloadFailsTask(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskGet, map[string]any{"names": []string{}})
	cpe := newFakeCPE(t, newServer(t, s), true)
	assert.Empty(t, cpe.run(t, informXML(testSerial)))
	assert.Equal(t, models.ACSTaskFailed, taskOf(t, s, d.ID).Status)
}

func TestSession_GetRPCMethodsFromCPE(t *testing.T) {
	s := testStore(t)
	cpe := newFakeCPE(t, newServer(t, s), true)
	resp := cpe.post(t, informXML(testSerial))
	require.Equal(t, "InformResponse", readRequest(t, resp).Name)
	resp = cpe.post(t, wrapBody(DefaultNamespace, `<cwmp:GetRPCMethods/>`))
	assert.Equal(t, "GetRPCMethodsResponse", readRequest(t, resp).Name)
	resp = cpe.post(t, "")
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
}

func TestSession_Concurrent(t *testing.T) {
	s := testStore(t)
	server := newServer(t, s)
	first := newFakeCPE(t, server, true)
	resp := first.post(t, informXML(testSerial))
	require.Equal(t, "InformResponse", readRequest(t, resp).Name)

	second := &fakeCPE{srv: first.srv, client: &http.Client{Transport: &http.Transport{}}}
	resp = second.post(t, informXML(testSerial))
	resp.Body.Close()
	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
	assert.NotEmpty(t, resp.Header.Get("Retry-After"))
}

func TestSession_IdleSessionIsReplaced(t *testing.T) {
	s := testStore(t)
	server := newServer(t, s)
	first := newFakeCPE(t, server, true)
	resp := first.post(t, informXML(testSerial))
	require.Equal(t, "InformResponse", readRequest(t, resp).Name)

	server.Sweep(time.Now().Add(sessionIdle + time.Second))
	second := newFakeCPE(t, server, true)
	assert.Empty(t, second.run(t, informXML(testSerial)))
}

func TestSweepRequeuesInflightTask(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskReboot, nil)
	server := newServer(t, s)
	cpe := newFakeCPE(t, server, true)
	require.Equal(t, "InformResponse", readRequest(t, cpe.post(t, informXML(testSerial))).Name)
	require.Equal(t, "Reboot", readRequest(t, cpe.post(t, "")).Name)

	server.Sweep(time.Now().Add(sessionIdle + time.Second))
	assert.Equal(t, models.ACSTaskQueued, taskOf(t, s, d.ID).Status)
}

func TestSession_NonInformFirst(t *testing.T) {
	cpe := newFakeCPE(t, newServer(t, testStore(t)), true)
	resp := cpe.post(t, "")
	resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

	resp = cpe.post(t, wrapBody(DefaultNamespace, `<cwmp:RebootResponse/>`))
	resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestSession_BadXML(t *testing.T) {
	cpe := newFakeCPE(t, newServer(t, testStore(t)), true)
	resp := cpe.post(t, "<not-soap")
	resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestSession_BodyTooLarge(t *testing.T) {
	cpe := newFakeCPE(t, newServer(t, testStore(t)), true)
	resp := cpe.post(t, strings.Repeat("a", 5<<20))
	resp.Body.Close()
	assert.Equal(t, http.StatusRequestEntityTooLarge, resp.StatusCode)
}

func TestSession_BlockedIP(t *testing.T) {
	server := newServer(t, testStore(t))
	server.Limiter = NewAuthLimiter(1, time.Minute, time.Minute)
	server.Limiter.Fail("127.0.0.1")
	cpe := newFakeCPE(t, server, true)
	resp := cpe.post(t, informXML(testSerial))
	resp.Body.Close()
	assert.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
}

func TestSession_MethodNotAllowed(t *testing.T) {
	cpe := newFakeCPE(t, newServer(t, testStore(t)), true)
	resp, err := cpe.client.Get(cpe.srv.URL)
	require.NoError(t, err)
	resp.Body.Close()
	assert.Equal(t, http.StatusMethodNotAllowed, resp.StatusCode)
}

func TestSession_CookieFromOtherIPRejected(t *testing.T) {
	s := testStore(t)
	server := newServer(t, s)
	cpe := newFakeCPE(t, server, true)
	resp := cpe.post(t, informXML(testSerial))
	require.Equal(t, "InformResponse", readRequest(t, resp).Name)
	var cookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookie {
			cookie = c
		}
	}
	require.NotNil(t, cookie)

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(""))
	req.RemoteAddr = "10.9.9.9:4000"
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code, "a session is only continued from the address that authenticated it")
}

func TestSession_ConcurrentPostsOneSession(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskReboot, nil)
	server := newServer(t, s)
	cpe := newFakeCPE(t, server, true)
	require.Equal(t, "InformResponse", readRequest(t, cpe.post(t, informXML(testSerial))).Name)
	require.Equal(t, "Reboot", readRequest(t, cpe.post(t, "")).Name)

	var wg sync.WaitGroup
	codes := make(chan int, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp := cpe.send(t, wrapBody(DefaultNamespace, `<cwmp:RebootResponse/>`), "")
			resp.Body.Close()
			codes <- resp.StatusCode
		}()
	}
	wg.Wait()
	close(codes)
	for code := range codes {
		assert.NotEqual(t, http.StatusInternalServerError, code)
	}
	assert.Equal(t, models.ACSTaskDone, taskOf(t, s, d.ID).Status)
}

func TestRebootCommandKeyFitsTR069(t *testing.T) {
	s := testStore(t)
	deviceWithTask(t, s, models.ACSTaskReboot, nil)
	var inner string
	cpe := newFakeCPE(t, newServer(t, s), true)
	cpe.script = func(req acsRequest) string { inner = req.Inner; return "" }
	cpe.run(t, informXML(testSerial))
	key := strings.TrimSuffix(strings.TrimPrefix(inner, "<CommandKey>"), "</CommandKey>")
	assert.LessOrEqual(t, len(key), 32, "CommandKey is string(32)")
	assert.NotEmpty(t, key)
}

func TestSession_SimultaneousInformsOneWins(t *testing.T) {
	s := testStore(t)
	server := newServer(t, s)
	srv := httptest.NewServer(server)
	defer srv.Close()
	const n = 10
	codes := make(chan int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cpe := &fakeCPE{srv: srv, client: &http.Client{Transport: &http.Transport{}}}
			resp := cpe.send(t, informXML(testSerial), "")
			resp.Body.Close()
			codes <- resp.StatusCode
		}()
	}
	wg.Wait()
	close(codes)
	ok := 0
	for code := range codes {
		if code == http.StatusOK {
			ok++
		}
	}
	assert.Equal(t, 1, ok, "one session per device, even for a device not yet stored")
}

func TestSession_SourceOutsideAllowlistRefused(t *testing.T) {
	server := newServer(t, testStore(t))
	allowed, err := ParseCIDRs([]string{"10.0.0.0/8"})
	require.NoError(t, err)
	server.Sources = allowed
	cpe := newFakeCPE(t, server, true)
	resp := cpe.post(t, informXML(testSerial))
	resp.Body.Close()
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)
}
