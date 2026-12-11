package tr064

import (
	"context"
	"encoding/xml"
	"strings"
)

type Service struct {
	Type string `xml:"serviceType"`
	ControlURL string `xml:"controlURL"`
	DescriptionURL string `xml:"SCPDURL"`
	Actions []Action `xml:"-"`
}

type Action struct {
	Name string `xml:"name"`
	Arguments []struct {
		Name string `xml:"name"`
		Direction string `xml:"direction"`
	} `xml:"argumentList>argument"`
}

type DeviceDescription struct {
	Manufacturer string `xml:"manufacturer"`
	Model string `xml:"modelName"`
	UDN string `xml:"UDN"`
	Services []Service `xml:"serviceList>service"`
	Children []DeviceDescription `xml:"deviceList>device"`
}

func ParseDescription(data []byte)(DeviceDescription,error){
	var root struct{ XMLName xml.Name `xml:"root"`; Device DeviceDescription `xml:"device"`}
	if len(data)>maxBody{return DeviceDescription{},ErrLimit}
	if xml.Unmarshal(data,&root)!=nil || root.Device.Model=="" {return DeviceDescription{},ErrResponse}
	return root.Device,nil
}

func (d DeviceDescription) AllServices() []Service {
	var out []Service
	var walk func(DeviceDescription,int)
	walk=func(node DeviceDescription,depth int){
		if depth>16 || len(out)>=128{return}
		for _,s:=range node.Services{if len(out)>=128{return};out=append(out,s)}
		for _,child:=range node.Children{walk(child,depth+1)}
	}
	walk(d,0);return out
}

func ParseActions(data []byte)([]Action,error){
	var root struct{XMLName xml.Name `xml:"scpd"`; Actions []Action `xml:"actionList>action"`}
	if len(data)>maxBody{return nil,ErrLimit}
	if xml.Unmarshal(data,&root)!=nil||len(root.Actions)>512{return nil,ErrResponse}
	return root.Actions,nil
}

func (c *Client) Describe(ctx context.Context)(DeviceDescription,[]byte,error){
	data,err:=c.request(ctx,"GET","/tr64desc.xml","",nil,false);if err!=nil{return DeviceDescription{},nil,err}
	d,err:=ParseDescription(data)
	if err!=nil || !(strings.Contains(strings.ToLower(d.Manufacturer),"avm")||strings.Contains(strings.ToLower(d.Manufacturer),"fritz")){return DeviceDescription{},nil,ErrResponse}
	return d,data,nil
}

func (c *Client) DescribeService(ctx context.Context,s Service)([]Action,[]byte,error){
	// SCPD documents must be same-origin. No credentials sent for descriptions.
	data,err:=c.request(ctx,"GET",s.DescriptionURL,"",nil,false);if err!=nil{return nil,nil,err}
	a,err:=ParseActions(data);return a,data,err
}

func (c *Client) Read(ctx context.Context,s Service,action string)(map[string]string,[]byte,error){
	if !ReadAllowed(s.Type,action){return nil,nil,ErrDenied}
	found:=false
	for _,a:=range s.Actions{if a.Name==action{
		found=true;for _,arg:=range a.Arguments{if arg.Direction!="out"{return nil,nil,ErrDenied}}
	}}
	if !found{return nil,nil,ErrDenied}
	// The zero-input, exact allowlisted names above are safe XML literals.
	payload:=[]byte(`<?xml version="1.0" encoding="utf-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:`+action+` xmlns:u="`+s.Type+`"></u:`+action+`></s:Body></s:Envelope>`)
	data,err:=c.request(ctx,"POST",s.ControlURL,"\""+s.Type+"#"+action+"\"",payload,true);if err!=nil{return nil,nil,err}
	v,err:=parseResponse(data,s.Type,action);return v,data,err
}

func parseResponse(data []byte,service,action string)(map[string]string,error){
	var root struct{
		XMLName xml.Name `xml:"http://schemas.xmlsoap.org/soap/envelope/ Envelope"`
		Body struct{Responses []struct{
			XMLName xml.Name
			Fields []struct{XMLName xml.Name; Value string `xml:",chardata"`} `xml:",any"`
		} `xml:",any"`} `xml:"http://schemas.xmlsoap.org/soap/envelope/ Body"`
	}
	if len(data)>maxBody || xml.Unmarshal(data,&root)!=nil||len(root.Body.Responses)!=1{return nil,ErrResponse}
	r:=root.Body.Responses[0]
	if r.XMLName.Local!=action+"Response"||r.XMLName.Space!=service{return nil,ErrResponse}
	m:=map[string]string{}
	for _,f:=range r.Fields{if _,ok:=m[f.XMLName.Local];ok{return nil,ErrResponse};m[f.XMLName.Local]=f.Value}
	return m,nil
}

// ReadMesh retrieves only a same-origin path returned by the verified Hosts action.
// Caller must first obtain that path through Read; no auth retry/redirect.
func (c *Client) ReadMesh(ctx context.Context, s Service)([]byte,error){
	m,_,err:=c.Read(ctx,s,"X_AVM-DE_GetMeshListPath");if err!=nil{return nil,err}
	p:=m["NewX_AVM-DE_MeshListPath"];if p==""{return nil,ErrResponse}
	return c.request(ctx,"GET",p,"",nil,false)
}
