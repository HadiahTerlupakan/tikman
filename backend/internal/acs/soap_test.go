package acs

import (
	"bytes"
	"encoding/xml"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func decodeFixture(t *testing.T, name string) *Envelope {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	require.NoError(t, err)
	defer f.Close()
	env, err := Decode(f)
	require.NoError(t, err)
	require.NotNil(t, env)
	return env
}

func TestDecodeInform_TR098(t *testing.T) {
	env := decodeFixture(t, "inform_tr098.xml")
	assert.Equal(t, "urn:dslforum-org:cwmp-1-0", env.NS)
	assert.Equal(t, "inform-7", env.ID)

	in, ok := env.Body.(*Inform)
	require.True(t, ok, "body is %T", env.Body)
	assert.Equal(t, DeviceID{Manufacturer: "HSGQ", OUI: "001122", ProductClass: "HG6143D", SerialNumber: "HSGQ12345678"}, in.DeviceID)
	assert.Equal(t, []string{"0 BOOTSTRAP", "1 BOOT"}, in.Events)
	require.Len(t, in.ParameterList, 3)
	assert.Equal(t, ParamValue{
		Name:  "InternetGatewayDevice.ManagementServer.ConnectionRequestURL",
		Value: "http://10.12.8.20:7547/cr",
		Type:  "xsd:string",
	}, in.ParameterList[1])
}

func TestDecodeInform_TR181(t *testing.T) {
	env := decodeFixture(t, "inform_tr181.xml")
	assert.Equal(t, "urn:dslforum-org:cwmp-1-2", env.NS)
	in := env.Body.(*Inform)
	assert.Equal(t, "Device.DeviceInfo.SoftwareVersion", in.ParameterList[0].Name)
	assert.Equal(t, []string{"2 PERIODIC"}, in.Events)
}

func TestDecodeGPVResponse(t *testing.T) {
	env := decodeFixture(t, "gpv_response.xml")
	resp := env.Body.(*GetParameterValuesResponse)
	require.Len(t, resp.Params, 2)
	assert.Equal(t, "SBL & Co", resp.Params[0].Value)
	assert.Equal(t, ParamValue{Name: "InternetGatewayDevice.ManagementServer.PeriodicInformInterval", Value: "300", Type: "xsd:unsignedInt"}, resp.Params[1])
}

func TestDecodeFault(t *testing.T) {
	env := decodeFixture(t, "fault.xml")
	f, ok := env.Body.(*Fault)
	require.True(t, ok, "body is %T", env.Body)
	assert.Equal(t, "9003", f.Code)
	assert.Equal(t, "Invalid arguments", f.String)
	assert.Equal(t, []SetFault{{Name: "InternetGatewayDevice.X.Y", Code: "9005", String: "Invalid parameter name"}}, f.SetFaults)
}

func TestDecodeSmallResponses(t *testing.T) {
	cases := map[string]any{
		`<cwmp:SetParameterValuesResponse><Status>1</Status></cwmp:SetParameterValuesResponse>`:                 &SetParameterValuesResponse{Status: 1},
		`<cwmp:AddObjectResponse><InstanceNumber>3</InstanceNumber><Status>0</Status></cwmp:AddObjectResponse>`: &AddObjectResponse{InstanceNumber: 3},
		`<cwmp:DeleteObjectResponse><Status>0</Status></cwmp:DeleteObjectResponse>`:                             &DeleteObjectResponse{},
		`<cwmp:RebootResponse/>`:                    &RebootResponse{},
		`<cwmp:FactoryResetResponse/>`:              &FactoryResetResponse{},
		`<cwmp:GetRPCMethods></cwmp:GetRPCMethods>`: &GetRPCMethods{},
		`<cwmp:GetParameterNamesResponse><ParameterList><ParameterInfoStruct><Name>Device.A.</Name><Writable>0</Writable></ParameterInfoStruct><ParameterInfoStruct><Name>Device.A.B</Name><Writable>true</Writable></ParameterInfoStruct></ParameterList></cwmp:GetParameterNamesResponse>`: &GetParameterNamesResponse{Params: []ParamInfo{{Name: "Device.A."}, {Name: "Device.A.B", Writable: true}}},
		`<cwmp:TransferComplete><CommandKey>k1</CommandKey><FaultStruct><FaultCode>0</FaultCode><FaultString></FaultString></FaultStruct></cwmp:TransferComplete>`:                                                                                                                           &TransferComplete{CommandKey: "k1", FaultCode: "0"},
	}
	for body, want := range cases {
		env, err := Decode(strings.NewReader(wrapBody("urn:dslforum-org:cwmp-1-0", body)))
		require.NoError(t, err, body)
		assert.Equal(t, want, env.Body, body)
	}
}

func TestDecodeEmpty(t *testing.T) {
	env, err := Decode(strings.NewReader("  \r\n"))
	assert.NoError(t, err)
	assert.Nil(t, env)
}

func TestDecodeRejectsDoctype(t *testing.T) {
	doc := `<?xml version="1.0"?><!DOCTYPE x [<!ENTITY a "b">]>` + wrapBody("urn:dslforum-org:cwmp-1-0", `<cwmp:RebootResponse/>`)
	_, err := Decode(strings.NewReader(doc))
	assert.True(t, errors.Is(err, ErrDoctype), "got %v", err)
}

func TestDecodeRejectsUnknownNamespace(t *testing.T) {
	_, err := Decode(strings.NewReader(wrapBody("urn:example:cwmp-9", `<cwmp:RebootResponse/>`)))
	assert.True(t, errors.Is(err, ErrNamespace), "got %v", err)
}

func TestDecodeRejectsUnknownBody(t *testing.T) {
	_, err := Decode(strings.NewReader(wrapBody("urn:dslforum-org:cwmp-1-0", `<cwmp:Kick/>`)))
	assert.Error(t, err)
}

// parsed is how a CPE would read what the ACS sent: by element name, ignoring
// namespace prefixes.
type parsed struct {
	Header struct {
		ID string `xml:"ID"`
	} `xml:"Header"`
	Body struct {
		Inner struct {
			XMLName xml.Name
			Inner   string `xml:",innerxml"`
		} `xml:",any"`
	} `xml:"Body"`
}

func encodeAndParse(t *testing.T, env *Envelope) (string, parsed) {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, Encode(&buf, env))
	var p parsed
	require.NoError(t, xml.Unmarshal(buf.Bytes(), &p), buf.String())
	return buf.String(), p
}

func TestEncodeEchoesNamespaceAndID(t *testing.T) {
	out, p := encodeAndParse(t, &Envelope{NS: "urn:dslforum-org:cwmp-1-2", ID: "42", Body: &GetParameterValues{Names: []string{"Device.A", "Device.<B>"}}})
	assert.Contains(t, out, `xmlns:cwmp="urn:dslforum-org:cwmp-1-2"`)
	assert.Contains(t, out, `<cwmp:ID soap:mustUnderstand="1">42</cwmp:ID>`)
	assert.Equal(t, "42", p.Header.ID)
	assert.Equal(t, "GetParameterValues", p.Body.Inner.XMLName.Local)
	assert.Equal(t, "urn:dslforum-org:cwmp-1-2", p.Body.Inner.XMLName.Space)
	assert.Contains(t, out, `<ParameterNames soap-enc:arrayType="xsd:string[2]"><string>Device.A</string><string>Device.&lt;B&gt;</string></ParameterNames>`)
}

func TestEncodeDefaultsNamespace(t *testing.T) {
	out, _ := encodeAndParse(t, &Envelope{Body: &InformResponse{}})
	assert.Contains(t, out, `xmlns:cwmp="urn:dslforum-org:cwmp-1-0"`)
	assert.Contains(t, out, `<cwmp:InformResponse><MaxEnvelopes>1</MaxEnvelopes></cwmp:InformResponse>`)
}

func TestEncodeSetParameterValuesTypes(t *testing.T) {
	out, _ := encodeAndParse(t, &Envelope{ID: "1", Body: &SetParameterValues{
		Key:    "k",
		Params: []ParamValue{{Name: "Device.ManagementServer.PeriodicInformInterval", Value: "300", Type: "xsd:unsignedInt"}, {Name: "Device.X", Value: "a&b"}},
	}})
	assert.Contains(t, out, `<ParameterList soap-enc:arrayType="cwmp:ParameterValueStruct[2]">`)
	assert.Contains(t, out, `<Value xsi:type="xsd:unsignedInt">300</Value>`)
	assert.Contains(t, out, `<Value xsi:type="xsd:string">a&amp;b</Value>`, "type defaults to xsd:string")
	assert.Contains(t, out, `<ParameterKey>k</ParameterKey>`)
}

func TestEncodeEveryRequest(t *testing.T) {
	cases := map[any]string{
		&GetParameterNames{Path: "Device.", NextLevel: false}: `<cwmp:GetParameterNames><ParameterPath>Device.</ParameterPath><NextLevel>false</NextLevel></cwmp:GetParameterNames>`,
		&AddObject{Path: "Device.A.", Key: "k"}:               `<cwmp:AddObject><ObjectName>Device.A.</ObjectName><ParameterKey>k</ParameterKey></cwmp:AddObject>`,
		&DeleteObject{Path: "Device.A.2.", Key: "k"}:          `<cwmp:DeleteObject><ObjectName>Device.A.2.</ObjectName><ParameterKey>k</ParameterKey></cwmp:DeleteObject>`,
		&Reboot{Key: "t1"}:                                    `<cwmp:Reboot><CommandKey>t1</CommandKey></cwmp:Reboot>`,
		&FactoryReset{}:                                       `<cwmp:FactoryReset></cwmp:FactoryReset>`,
		&TransferCompleteResponse{}:                           `<cwmp:TransferCompleteResponse></cwmp:TransferCompleteResponse>`,
		&GetRPCMethodsResponse{}:                              `<MethodList soap-enc:arrayType="xsd:string[`,
	}
	for body, want := range cases {
		out, _ := encodeAndParse(t, &Envelope{ID: "1", Body: body})
		assert.Contains(t, out, want)
	}
}

func TestEncodeRejectsCPEBody(t *testing.T) {
	assert.Error(t, Encode(&bytes.Buffer{}, &Envelope{Body: &Inform{}}))
}

func wrapBody(ns, body string) string {
	return `<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/" xmlns:cwmp="` + ns + `"><soap:Header><cwmp:ID soap:mustUnderstand="1">9</cwmp:ID></soap:Header><soap:Body>` + body + `</soap:Body></soap:Envelope>`
}
