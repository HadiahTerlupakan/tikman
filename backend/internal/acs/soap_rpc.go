package acs

import (
	"encoding/xml"
	"strings"
)

// DeviceID is how a CPE names itself in an Inform.
type DeviceID struct {
	Manufacturer string `xml:"Manufacturer"`
	OUI          string `xml:"OUI"`
	ProductClass string `xml:"ProductClass"`
	SerialNumber string `xml:"SerialNumber"`
}

// ParamValue is one parameter's name, value and xsd type.
type ParamValue struct {
	Name  string
	Value string
	Type  string
}

// UnmarshalXML reads a ParameterValueStruct, whose type is an attribute of Value.
func (p *ParamValue) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var raw struct {
		Name  string `xml:"Name"`
		Value struct {
			Type string `xml:"type,attr"`
			Text string `xml:",chardata"`
		} `xml:"Value"`
	}
	if err := d.DecodeElement(&raw, &start); err != nil {
		return err
	}
	*p = ParamValue{Name: raw.Name, Value: raw.Value.Text, Type: raw.Value.Type}
	return nil
}

// ParamInfo is one entry of a GetParameterNamesResponse.
type ParamInfo struct {
	Name     string
	Writable bool
}

// UnmarshalXML reads a ParameterInfoStruct; CPEs send Writable as 0/1 or false/true.
func (p *ParamInfo) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var raw struct {
		Name     string `xml:"Name"`
		Writable string `xml:"Writable"`
	}
	if err := d.DecodeElement(&raw, &start); err != nil {
		return err
	}
	w := strings.TrimSpace(raw.Writable)
	*p = ParamInfo{Name: raw.Name, Writable: w == "1" || strings.EqualFold(w, "true")}
	return nil
}

// Inform opens every session.
type Inform struct {
	DeviceID      DeviceID     `xml:"DeviceId"`
	Events        []string     `xml:"Event>EventStruct>EventCode"`
	ParameterList []ParamValue `xml:"ParameterList>ParameterValueStruct"`
}

// GetParameterNamesResponse answers GetParameterNames.
type GetParameterNamesResponse struct {
	Params []ParamInfo `xml:"ParameterList>ParameterInfoStruct"`
}

// GetParameterValuesResponse answers GetParameterValues.
type GetParameterValuesResponse struct {
	Params []ParamValue `xml:"ParameterList>ParameterValueStruct"`
}

// SetParameterValuesResponse answers SetParameterValues. Status 1 means the
// values apply after a reboot.
type SetParameterValuesResponse struct {
	Status int `xml:"Status"`
}

// AddObjectResponse answers AddObject.
type AddObjectResponse struct {
	InstanceNumber int `xml:"InstanceNumber"`
	Status         int `xml:"Status"`
}

// DeleteObjectResponse answers DeleteObject.
type DeleteObjectResponse struct {
	Status int `xml:"Status"`
}

// RebootResponse answers Reboot.
type RebootResponse struct{}

// FactoryResetResponse answers FactoryReset.
type FactoryResetResponse struct{}

// GetRPCMethods is a CPE asking which methods the ACS supports; some ask
// before anything else.
type GetRPCMethods struct{}

// TransferComplete reports the end of a Download or Upload.
type TransferComplete struct {
	CommandKey  string `xml:"CommandKey"`
	FaultCode   string `xml:"FaultStruct>FaultCode"`
	FaultString string `xml:"FaultStruct>FaultString"`
}

// SetFault is the per-parameter detail of a SetParameterValues fault.
type SetFault struct {
	Name   string `xml:"ParameterName"`
	Code   string `xml:"FaultCode"`
	String string `xml:"FaultString"`
}

// Fault is a CWMP fault a CPE answered an RPC with.
type Fault struct {
	Code      string     `xml:"FaultCode"`
	String    string     `xml:"FaultString"`
	SetFaults []SetFault `xml:"SetParameterValuesFault"`
}

// InformResponse answers Inform.
type InformResponse struct{}

// GetRPCMethodsResponse answers GetRPCMethods.
type GetRPCMethodsResponse struct{}

// GetParameterNames asks for the names under Path.
type GetParameterNames struct {
	Path      string
	NextLevel bool
}

// GetParameterValues asks for the values of Names; a name ending in "." is a
// whole subtree.
type GetParameterValues struct {
	Names []string
}

// SetParameterValues sets Params; Key becomes the CPE's ParameterKey.
type SetParameterValues struct {
	Params []ParamValue
	Key    string
}

// AddObject creates an instance under Path.
type AddObject struct {
	Path string
	Key  string
	// params are set on the new instance, named relative to it.
	params []ParamValue
}

// DeleteObject deletes the instance at Path.
type DeleteObject struct {
	Path string
	Key  string
}

// Reboot reboots the CPE; Key comes back in the "M Reboot" Inform.
type Reboot struct {
	Key string
}

// FactoryReset resets the CPE to factory defaults.
type FactoryReset struct{}

// TransferCompleteResponse answers TransferComplete.
type TransferCompleteResponse struct{}

// cpeBodies are the bodies a CPE may send, by element name.
var cpeBodies = map[string]func() any{
	"Inform":                     func() any { return &Inform{} },
	"GetParameterNamesResponse":  func() any { return &GetParameterNamesResponse{} },
	"GetParameterValuesResponse": func() any { return &GetParameterValuesResponse{} },
	"SetParameterValuesResponse": func() any { return &SetParameterValuesResponse{} },
	"AddObjectResponse":          func() any { return &AddObjectResponse{} },
	"DeleteObjectResponse":       func() any { return &DeleteObjectResponse{} },
	"RebootResponse":             func() any { return &RebootResponse{} },
	"FactoryResetResponse":       func() any { return &FactoryResetResponse{} },
	"GetRPCMethods":              func() any { return &GetRPCMethods{} },
	"TransferComplete":           func() any { return &TransferComplete{} },
}
