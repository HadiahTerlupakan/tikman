package acs

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tikman/olt-provisioning/internal/models"
	"github.com/tikman/olt-provisioning/internal/utils"
)

const (
	pppTable    = "InternetGatewayDevice.WANDevice.1.WANConnectionDevice.1.WANPPPConnection."
	pppInstance = pppTable + "3."
	addAnswer   = `<cwmp:AddObjectResponse><InstanceNumber>3</InstanceNumber><Status>0</Status></cwmp:AddObjectResponse>`
	spvFault    = `<soap:Fault><faultcode>Client</faultcode><faultstring>CWMP fault</faultstring><detail><cwmp:Fault><FaultCode>9007</FaultCode><FaultString>Invalid parameter value</FaultString></cwmp:Fault></detail></soap:Fault>`
)

func newInstanceValues() string {
	return `<cwmp:GetParameterValuesResponse><ParameterList>` +
		`<ParameterValueStruct><Name>` + pppInstance + `Username</Name><Value xsi:type="xsd:string">u</Value></ParameterValueStruct>` +
		`<ParameterValueStruct><Name>` + pppInstance + `Name</Name><Value xsi:type="xsd:string">PPP2</Value></ParameterValueStruct>` +
		`</ParameterList></cwmp:GetParameterValuesResponse>`
}

// The new connection is configured and read back in the session that made
// it, so the page shows it without a refresh and the password travels
// encrypted until it is on the wire.
func TestSession_AddObjectWithParams(t *testing.T) {
	s := testStore(t)
	enc, err := utils.Encrypt("rahasia-ppp", testKey)
	require.NoError(t, err)
	d := deviceWithTask(t, s, models.ACSTaskAddObject, map[string]any{"path": pppTable, "params": []map[string]any{
		{"name": "Username", "value": "u", "type": "xsd:string"},
		{"name": "Password", "value": enc, "type": "xsd:string", "secret": true},
	}})
	inner := map[string]string{}
	cpe := newFakeCPE(t, newServer(t, s), true)
	cpe.script = func(req acsRequest) string {
		inner[req.Name] = req.Inner
		switch req.Name {
		case "AddObject":
			return addAnswer
		case "GetParameterValues":
			return newInstanceValues()
		}
		return ""
	}

	assert.Equal(t, []string{"AddObject", "SetParameterValues", "GetParameterValues"}, cpe.run(t, informXML(testSerial)))
	assert.Contains(t, inner["SetParameterValues"], "<Name>"+pppInstance+"Username</Name>")
	assert.Contains(t, inner["SetParameterValues"], "<Name>"+pppInstance+"Password</Name>")
	assert.Contains(t, inner["SetParameterValues"], "rahasia-ppp")
	assert.NotContains(t, inner["SetParameterValues"], enc)
	assert.Contains(t, inner["GetParameterValues"], "<string>"+pppInstance+"</string>")
	var name models.ACSParameter
	require.NoError(t, s.DB.First(&name, "device_id = ? AND path = ?", d.ID, pppInstance+"Name").Error)
	assert.Equal(t, "PPP2", name.Value)
	assert.Equal(t, models.ACSTaskDone, taskOf(t, s, d.ID).Status)
}

// A connection the CPE refused to configure is removed again, and a
// retryable fault must not add a second instance in the same session.
func TestSession_AddObjectRollsBackOnSetFault(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskAddObject, map[string]any{"path": pppTable, "params": []map[string]any{
		{"name": "X_ZTE-COM_VLANID", "value": "99999", "type": "xsd:unsignedInt"},
	}})
	var deleted string
	cpe := newFakeCPE(t, newServer(t, s), true)
	cpe.script = func(req acsRequest) string {
		switch req.Name {
		case "AddObject":
			return addAnswer
		case "SetParameterValues":
			return spvFault
		case "DeleteObject":
			deleted = req.Inner
		}
		return ""
	}

	assert.Equal(t, []string{"AddObject", "SetParameterValues", "DeleteObject"}, cpe.run(t, informXML(testSerial)))
	assert.Contains(t, deleted, "<ObjectName>"+pppInstance+"</ObjectName>")
	task := taskOf(t, s, d.ID)
	assert.Equal(t, "9007", task.FaultCode)
	assert.Equal(t, "Invalid parameter value", task.FaultString)
	assert.Equal(t, 1, task.Attempts)
}

func TestSession_AddObjectRollbackFaultStillFailsWithSetFault(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskAddObject, map[string]any{"path": pppTable, "params": []map[string]any{
		{"name": "Name", "value": "x", "type": "xsd:string"},
	}})
	cpe := newFakeCPE(t, newServer(t, s), true)
	cpe.script = func(req acsRequest) string {
		if req.Name == "AddObject" {
			return addAnswer
		}
		return spvFault
	}
	assert.Equal(t, []string{"AddObject", "SetParameterValues", "DeleteObject"}, cpe.run(t, informXML(testSerial)))
	task := taskOf(t, s, d.ID)
	assert.Equal(t, "9007", task.FaultCode)
	assert.Equal(t, models.ACSTaskFailed, task.Status, "the instance may still be there, so a retry could add a second")
}

// Once the instance exists, a failed read-back must not send the task round
// again to add another one.
func TestSession_AddObjectReadBackFaultDoesNotRetry(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskAddObject, map[string]any{"path": pppTable})
	cpe := newFakeCPE(t, newServer(t, s), true)
	cpe.script = func(req acsRequest) string {
		if req.Name == "AddObject" {
			return addAnswer
		}
		return spvFault
	}
	assert.Equal(t, []string{"AddObject", "GetParameterValues"}, cpe.run(t, informXML(testSerial)))
	assert.Equal(t, models.ACSTaskFailed, taskOf(t, s, d.ID).Status)
}

func TestSession_AddObjectWithoutParamsReadsBack(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskAddObject, map[string]any{"path": pppTable})
	var asked string
	cpe := newFakeCPE(t, newServer(t, s), true)
	cpe.script = func(req acsRequest) string {
		switch req.Name {
		case "AddObject":
			return addAnswer
		case "GetParameterValues":
			asked = req.Inner
			return newInstanceValues()
		}
		return ""
	}
	assert.Equal(t, []string{"AddObject", "GetParameterValues"}, cpe.run(t, informXML(testSerial)))
	assert.Contains(t, asked, "<string>"+pppInstance+"</string>")
	assert.Equal(t, models.ACSTaskDone, taskOf(t, s, d.ID).Status)
}

func TestSession_AddObjectWithUndecryptableSecretSendsNothing(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskAddObject, map[string]any{"path": pppTable, "params": []map[string]any{
		{"name": "Password", "value": "not-ciphertext", "type": "xsd:string", "secret": true},
	}})
	cpe := newFakeCPE(t, newServer(t, s), true)
	assert.Empty(t, cpe.run(t, informXML(testSerial)))
	assert.Equal(t, models.ACSTaskFailed, taskOf(t, s, d.ID).Status)
}

// Deleting .2. must leave .20. alone, and a "_" in the path is a letter, not
// a LIKE wildcard.
func TestSession_DeleteObjectDropsStoredSubtree(t *testing.T) {
	const zteTable = "InternetGatewayDevice.X_ZTE-COM_WAN.1."
	cases := []struct{ path, gone, kept string }{
		{pppTable + "2.", pppTable + "2.Username", pppTable + "20.Username"},
		{zteTable, zteTable + "Name", "InternetGatewayDevice.XAZTE-COM_WAN.1.Name"},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			s := testStore(t)
			d := deviceWithTask(t, s, models.ACSTaskDeleteObject, map[string]any{"path": c.path})
			require.NoError(t, s.SaveValues(d.ID, []ParamValue{{Name: c.gone, Value: "a"}, {Name: c.path + "Enable", Value: "1"}, {Name: c.kept, Value: "b"}}))
			cpe := newFakeCPE(t, newServer(t, s), true)
			assert.Equal(t, []string{"DeleteObject"}, cpe.run(t, informXML(testSerial)))

			var paths []string
			require.NoError(t, s.DB.Model(&models.ACSParameter{}).Where("device_id = ?", d.ID).Pluck("path", &paths).Error)
			assert.Contains(t, paths, c.kept)
			assert.NotContains(t, paths, c.gone)
			assert.NotContains(t, paths, c.path+"Enable")
			assert.Equal(t, models.ACSTaskDone, taskOf(t, s, d.ID).Status)
		})
	}
}

// An AddObject sent but never answered may have made the instance, so a
// session that ends there must not let the next one add a second.
func TestSweepFailsUnansweredAddObject(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskAddObject, map[string]any{"path": pppTable})
	server := newServer(t, s)
	cpe := newFakeCPE(t, server, true)
	require.Equal(t, "InformResponse", readRequest(t, cpe.post(t, informXML(testSerial))).Name)
	require.Equal(t, "AddObject", readRequest(t, cpe.post(t, "")).Name)

	server.Sweep(time.Now().Add(sessionIdle + time.Second))
	task := taskOf(t, s, d.ID)
	assert.Equal(t, models.ACSTaskFailed, task.Status)
	assert.Contains(t, task.FaultString, "periksa daftar WAN")
}

// A fault to the AddObject itself means the CPE made nothing: it retries.
func TestSession_AddObjectFaultRetries(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskAddObject, map[string]any{"path": pppTable})
	cpe := newFakeCPE(t, newServer(t, s), true)
	cpe.script = func(acsRequest) string {
		return `<soap:Fault><faultcode>Server</faultcode><faultstring>CWMP fault</faultstring><detail><cwmp:Fault><FaultCode>9001</FaultCode><FaultString>Request denied</FaultString></cwmp:Fault></detail></soap:Fault>`
	}
	assert.Equal(t, []string{"AddObject"}, cpe.run(t, informXML(testSerial)))
	assert.Equal(t, models.ACSTaskQueued, taskOf(t, s, d.ID).Status)
}

// A retried delete finds the object gone (9005): the stored copy goes too.
func TestSession_DeleteObjectAlreadyGone(t *testing.T) {
	s := testStore(t)
	d := deviceWithTask(t, s, models.ACSTaskDeleteObject, map[string]any{"path": pppInstance})
	require.NoError(t, s.SaveValues(d.ID, []ParamValue{{Name: pppInstance + "Username", Value: "u"}}))
	cpe := newFakeCPE(t, newServer(t, s), true)
	cpe.script = func(acsRequest) string {
		return `<soap:Fault><faultcode>Client</faultcode><faultstring>CWMP fault</faultstring><detail><cwmp:Fault><FaultCode>9005</FaultCode><FaultString>Invalid parameter name</FaultString></cwmp:Fault></detail></soap:Fault>`
	}
	assert.Equal(t, []string{"DeleteObject"}, cpe.run(t, informXML(testSerial)))
	var n int64
	require.NoError(t, s.DB.Model(&models.ACSParameter{}).Where("device_id = ? AND path LIKE ?", d.ID, pppInstance+"%").Count(&n).Error)
	assert.Zero(t, n)
	assert.Equal(t, models.ACSTaskDone, taskOf(t, s, d.ID).Status)
}
