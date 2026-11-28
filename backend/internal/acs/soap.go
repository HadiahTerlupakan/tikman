// Package acs is TikMan's own TR-069 (CWMP) auto-configuration server.
package acs

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// DefaultNamespace is the CWMP namespace used when the CPE has not said one.
const DefaultNamespace = "urn:dslforum-org:cwmp-1-0"

// cwmpNamespaces are the CWMP versions accepted; replies use the CPE's own.
var cwmpNamespaces = map[string]bool{
	"urn:dslforum-org:cwmp-1-0": true,
	"urn:dslforum-org:cwmp-1-1": true,
	"urn:dslforum-org:cwmp-1-2": true,
	"urn:dslforum-org:cwmp-1-3": true,
	"urn:dslforum-org:cwmp-1-4": true,
}

// acsMethods is what GetRPCMethodsResponse advertises.
var acsMethods = []string{"Inform", "GetRPCMethods", "TransferComplete"}

// Decode errors.
var (
	ErrDoctype     = errors.New("acs: DOCTYPE not allowed")
	ErrNamespace   = errors.New("acs: unknown CWMP namespace")
	ErrUnsupported = errors.New("acs: unsupported CWMP body")
	ErrNoBody      = errors.New("acs: envelope has no body")
)

// Envelope is one SOAP message: its CWMP namespace, cwmp:ID and body.
type Envelope struct {
	NS   string
	ID   string
	Body any
}

// Decode reads one envelope sent by a CPE. An empty body (the CPE has nothing
// more to say) decodes to nil.
func Decode(r io.Reader) (*Envelope, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, nil
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	// shortcut: any declared charset is read as UTF-8; CWMP payloads are ASCII
	// in practice. Decode properly if a CPE turns up with Latin-1 names.
	dec.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }

	env := &Envelope{}
	inBody := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil, ErrNoBody
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.Directive:
			return nil, ErrDoctype
		case xml.StartElement:
			done, err := env.visit(dec, t, &inBody)
			if err != nil || done {
				return envOrNil(env, err)
			}
		}
	}
}

func envOrNil(env *Envelope, err error) (*Envelope, error) {
	if err != nil {
		return nil, err
	}
	return env, nil
}

// visit handles one start element; done is true once the body is read.
func (env *Envelope) visit(dec *xml.Decoder, t xml.StartElement, inBody *bool) (bool, error) {
	switch {
	case *inBody:
		if env.NS == "" && cwmpNamespaces[t.Name.Space] {
			env.NS = t.Name.Space
		}
		if env.NS == "" {
			return false, ErrNamespace
		}
		body, err := decodeBody(dec, t)
		env.Body = body
		return true, err
	case t.Name.Local == "Envelope":
		return false, env.readNamespace(t.Attr)
	case t.Name.Local == "ID":
		return false, dec.DecodeElement(&env.ID, &t)
	case t.Name.Local == "Body":
		*inBody = true
	}
	return false, nil
}

// readNamespace takes the CWMP namespace declared on the Envelope. One that
// looks like CWMP but is not a known version is refused.
func (env *Envelope) readNamespace(attrs []xml.Attr) error {
	for _, a := range attrs {
		if a.Name.Space != "xmlns" || !strings.Contains(a.Value, "cwmp") {
			continue
		}
		if !cwmpNamespaces[a.Value] {
			return fmt.Errorf("%w: %s", ErrNamespace, a.Value)
		}
		env.NS = a.Value
	}
	return nil
}

func decodeBody(dec *xml.Decoder, t xml.StartElement) (any, error) {
	if t.Name.Local == "Fault" {
		var sf struct {
			Detail struct {
				Fault Fault `xml:"Fault"`
			} `xml:"detail"`
		}
		if err := dec.DecodeElement(&sf, &t); err != nil {
			return nil, err
		}
		return &sf.Detail.Fault, nil
	}
	newBody, ok := cpeBodies[t.Name.Local]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnsupported, t.Name.Local)
	}
	body := newBody()
	if err := dec.DecodeElement(body, &t); err != nil {
		return nil, err
	}
	return body, nil
}

// Encode writes one envelope from the ACS to a CPE.
func Encode(w io.Writer, e *Envelope) error {
	body, err := bodyXML(e.Body)
	if err != nil {
		return err
	}
	ns := e.NS
	if ns == "" {
		ns = DefaultNamespace
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	b.WriteString(`<soap:Envelope xmlns:soap="http://schemas.xmlsoap.org/soap/envelope/" xmlns:soap-enc="http://schemas.xmlsoap.org/soap/encoding/" xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:cwmp="`)
	b.WriteString(esc(ns))
	b.WriteString(`">`)
	if e.ID != "" {
		b.WriteString(`<soap:Header><cwmp:ID soap:mustUnderstand="1">` + esc(e.ID) + `</cwmp:ID></soap:Header>`)
	}
	b.WriteString(`<soap:Body>` + body + `</soap:Body></soap:Envelope>`)
	_, err = io.WriteString(w, b.String())
	return err
}

func bodyXML(body any) (string, error) {
	switch b := body.(type) {
	case *InformResponse:
		return `<cwmp:InformResponse><MaxEnvelopes>1</MaxEnvelopes></cwmp:InformResponse>`, nil
	case *GetRPCMethodsResponse:
		return wrap("GetRPCMethodsResponse", stringArray("MethodList", acsMethods)), nil
	case *TransferCompleteResponse:
		return wrap("TransferCompleteResponse", ""), nil
	case *GetParameterNames:
		return wrap("GetParameterNames", el("ParameterPath", b.Path)+el("NextLevel", strconv.FormatBool(b.NextLevel))), nil
	case *GetParameterValues:
		return wrap("GetParameterValues", stringArray("ParameterNames", b.Names)), nil
	case *SetParameterValues:
		return wrap("SetParameterValues", paramList(b.Params)+el("ParameterKey", b.Key)), nil
	case *AddObject:
		return wrap("AddObject", el("ObjectName", b.Path)+el("ParameterKey", b.Key)), nil
	case *DeleteObject:
		return wrap("DeleteObject", el("ObjectName", b.Path)+el("ParameterKey", b.Key)), nil
	case *Reboot:
		return wrap("Reboot", el("CommandKey", b.Key)), nil
	case *FactoryReset:
		return wrap("FactoryReset", ""), nil
	}
	return "", fmt.Errorf("%w: cannot send %T", ErrUnsupported, body)
}

func wrap(name, inner string) string {
	return "<cwmp:" + name + ">" + inner + "</cwmp:" + name + ">"
}

func el(name, text string) string {
	return "<" + name + ">" + esc(text) + "</" + name + ">"
}

func stringArray(name string, items []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<%s soap-enc:arrayType="xsd:string[%d]">`, name, len(items))
	for _, item := range items {
		b.WriteString(el("string", item))
	}
	b.WriteString("</" + name + ">")
	return b.String()
}

func paramList(params []ParamValue) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<ParameterList soap-enc:arrayType="cwmp:ParameterValueStruct[%d]">`, len(params))
	for _, p := range params {
		typ := p.Type
		if typ == "" {
			typ = "xsd:string"
		}
		b.WriteString(`<ParameterValueStruct>` + el("Name", p.Name))
		b.WriteString(`<Value xsi:type="` + esc(typ) + `">` + esc(p.Value) + `</Value></ParameterValueStruct>`)
	}
	b.WriteString("</ParameterList>")
	return b.String()
}

func esc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
