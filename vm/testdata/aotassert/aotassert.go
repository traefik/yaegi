// Package aotassert is a package of the host (aotassert_test.go): its
// interfaces have methods that name types of packages that have an AOT
// copy (encoding/json, encoding/asn1), T implements them, and its
// functions give values of such types in an any.
package aotassert

import (
	"encoding/asn1"
	"encoding/json"
	"encoding/xml"
	"log/slog"
	"strings"
)

type A interface{ M() }

// B names json.RawMessage, a named type of a package with an AOT copy.
type B interface{ Raw() json.RawMessage }

// V names such types as parameters and results, by value.
type V interface {
	Echo(r json.RawMessage) json.RawMessage
	Num(n json.Number) json.Number
	Enum(e asn1.Enumerated) asn1.Enumerated
	Bits(b asn1.BitString) asn1.BitString
	Name(n xml.Name) xml.Name
}

// C names unnamed types built from types of the copy, and a pointer.
type C interface {
	List() []json.RawMessage
	Ptr() *json.Decoder
	Each(f func(json.RawMessage) bool) map[string]json.RawMessage
}

type T struct{}

// Lv has the method of slog.Leveler, with the slog.Level of the host.
type Lv struct{}

func (Lv) Level() slog.Level { return slog.LevelWarn }

func (T) M()                   {}
func (T) Raw() json.RawMessage { return json.RawMessage("1") }

// Echo writes to r, then returns it: the caller sees the write.
func (T) Echo(r json.RawMessage) json.RawMessage { r[0] = '['; return r }
func (T) Num(n json.Number) json.Number          { return n + "1" }
func (T) Enum(e asn1.Enumerated) asn1.Enumerated { return e + 1 }
func (T) Bits(b asn1.BitString) asn1.BitString   { b.BitLength++; return b }
func (T) Name(n xml.Name) xml.Name               { n.Local += "!"; return n }

func (T) List() []json.RawMessage { return list }
func (T) Ptr() *json.Decoder      { return json.NewDecoder(strings.NewReader(`{"a":1}`)) }
func (T) Each(f func(json.RawMessage) bool) map[string]json.RawMessage {
	if f(json.RawMessage("9")) {
		return m
	}
	return nil
}

var (
	raw  json.RawMessage
	list []json.RawMessage
	m    map[string]json.RawMessage
	mp   map[string]*json.Decoder
)

// Reset sets the variables of the host that the functions below give.
func Reset() {
	raw = json.RawMessage("abc")
	list = []json.RawMessage{json.RawMessage("3"), json.RawMessage("4")}
	m = map[string]json.RawMessage{"a": json.RawMessage("1")}
	mp = map[string]*json.Decoder{}
}

// NewA returns a T as an A.
func NewA() A { return T{} }

// The values of the host, in an any.
func Raw() any     { return raw }
func RawPtr() any  { return &raw }
func RawPP() any   { p := &raw; return &p }
func RawList() any { return list }
func Map() any     { return m }
func MapP() any    { return mp }
func Enum() any    { return asn1.Enumerated(3) }
func Num() any     { return json.Number("5") }
func OID() any     { return asn1.ObjectIdentifier{1, 2} }
func Bits() any    { return asn1.BitString{Bytes: []byte{1}, BitLength: 8} }
func Dec() any     { return json.NewDecoder(strings.NewReader("1")) }
func SynErr() any  { return &json.SyntaxError{Offset: 3} }
func Fn() any      { return func(r json.RawMessage) bool { return len(r) > 0 } }
func Ch() any      { return make(chan json.RawMessage, 1) }
func Lev() any     { return Lv{} }

// What the host reads and writes in its variables.
func RawVal() string     { return string(raw) }
func MapLen() int        { return len(m) }
func SetMap(k, v string) { m[k] = json.RawMessage(v) }
func FillMapP()          { mp["d"] = json.NewDecoder(strings.NewReader("1")) }
