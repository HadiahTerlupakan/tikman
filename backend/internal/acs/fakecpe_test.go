package acs

import (
	"bytes"
	"encoding/xml"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

const maxFakeCPERounds = 50

// acsRequest is an RPC the ACS sent, as a CPE reads it.
type acsRequest struct {
	ID    string
	Name  string
	Inner string
}

// fakeCPE plays a CPE against a real Server. script answers each RPC with a
// body (the inner XML of soap:Body); nil uses defaultAnswer.
type fakeCPE struct {
	srv    *httptest.Server
	client *http.Client
	script func(req acsRequest) string
	authz  func(req *http.Request)
}

func newServer(t *testing.T, s *Store) *Server {
	t.Helper()
	return &Server{
		Store:   s,
		Digest:  NewDigestServer("acs"),
		Limiter: NewAuthLimiter(20, minuteForTests, minuteForTests),
		Auth:    allowAll{},
		Logger:  zap.NewNop(),
	}
}

type allowAll struct{}

func (allowAll) Authenticate(*http.Request, *Inform) AuthResult { return AuthOK }

func newFakeCPE(t *testing.T, server *Server, jar bool) *fakeCPE {
	t.Helper()
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)
	transport := &http.Transport{MaxConnsPerHost: 1, MaxIdleConnsPerHost: 1}
	client := &http.Client{Transport: transport}
	if jar {
		client.Jar, _ = cookiejar.New(nil)
	}
	return &fakeCPE{srv: srv, client: client}
}

func (f *fakeCPE) post(t *testing.T, body string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, f.srv.URL+"/", strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "text/xml")
	if f.authz != nil {
		f.authz(req)
	}
	resp, err := f.client.Do(req)
	require.NoError(t, err)
	return resp
}

// run informs and answers RPCs until the ACS ends the session; it returns
// the RPC names the ACS sent, in order.
func (f *fakeCPE) run(t *testing.T, inform string) []string {
	t.Helper()
	resp := f.post(t, inform)
	first := readRequest(t, resp)
	require.Equal(t, "InformResponse", first.Name)
	var sent []string
	answer := ""
	for round := 0; round < maxFakeCPERounds; round++ {
		resp = f.post(t, answer)
		if resp.StatusCode == http.StatusNoContent {
			resp.Body.Close()
			return sent
		}
		req := readRequest(t, resp)
		sent = append(sent, req.Name)
		answer = f.answer(req)
	}
	t.Fatal("session did not end")
	return nil
}

func (f *fakeCPE) answer(req acsRequest) string {
	body := defaultAnswer(req)
	if f.script != nil {
		if b := f.script(req); b != "" {
			body = b
		}
	}
	return wrapBody(DefaultNamespace, body)
}

func readRequest(t *testing.T, resp *http.Response) acsRequest {
	t.Helper()
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var p parsed
	require.NoError(t, xml.NewDecoder(bytes.NewReader(raw)).Decode(&p), string(raw))
	return acsRequest{ID: p.Header.ID, Name: p.Body.Inner.XMLName.Local, Inner: p.Body.Inner.Inner}
}

func defaultAnswer(req acsRequest) string {
	switch req.Name {
	case "GetParameterNames":
		return `<cwmp:GetParameterNamesResponse><ParameterList>` +
			`<ParameterInfoStruct><Name>InternetGatewayDevice.LANDevice.1.WLANConfiguration.1.SSID</Name><Writable>1</Writable></ParameterInfoStruct>` +
			`<ParameterInfoStruct><Name>InternetGatewayDevice.DeviceInfo.UpTime</Name><Writable>0</Writable></ParameterInfoStruct>` +
			`</ParameterList></cwmp:GetParameterNamesResponse>`
	case "GetParameterValues":
		return `<cwmp:GetParameterValuesResponse><ParameterList>` +
			`<ParameterValueStruct><Name>InternetGatewayDevice.LANDevice.1.WLANConfiguration.1.SSID</Name><Value xsi:type="xsd:string">SBL</Value></ParameterValueStruct>` +
			`<ParameterValueStruct><Name>InternetGatewayDevice.DeviceInfo.UpTime</Name><Value xsi:type="xsd:unsignedInt">42</Value></ParameterValueStruct>` +
			`</ParameterList></cwmp:GetParameterValuesResponse>`
	case "SetParameterValues":
		return `<cwmp:SetParameterValuesResponse><Status>0</Status></cwmp:SetParameterValuesResponse>`
	}
	return "<cwmp:" + req.Name + "Response/>"
}

func informXML(serial string, events ...string) string {
	var ev strings.Builder
	for _, e := range events {
		ev.WriteString("<EventStruct><EventCode>" + e + "</EventCode><CommandKey/></EventStruct>")
	}
	return wrapBody(DefaultNamespace, `<cwmp:Inform><DeviceId><Manufacturer>HSGQ</Manufacturer><OUI>001122</OUI><ProductClass>HG6143D</ProductClass><SerialNumber>`+serial+`</SerialNumber></DeviceId>`+
		`<Event>`+ev.String()+`</Event><MaxEnvelopes>1</MaxEnvelopes><RetryCount>0</RetryCount>`+
		`<ParameterList><ParameterValueStruct><Name>InternetGatewayDevice.ManagementServer.ConnectionRequestURL</Name><Value xsi:type="xsd:string">http://127.0.0.1:1/cr</Value></ParameterValueStruct></ParameterList></cwmp:Inform>`)
}
