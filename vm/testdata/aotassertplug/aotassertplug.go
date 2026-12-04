// Package aotassertplug asserts values of the host package aotassert to
// types that name encoding/json and encoding/asn1, which are AOT copies in
// AOT mode.
package aotassertplug

import (
	"encoding/asn1"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/traefik/yaegi/v2/vm/testdata/aotassert"
)

// Values asserts values of the host to named types whose values convert to
// the type of the copy, and calls methods of the host that name them: the
// result is the same in every mode.
func Values() string {
	aotassert.Reset()
	a := aotassert.NewA()
	out := ""

	// The methods of a native interface, and of an interface of the program.
	bv, b := a.(aotassert.B)
	pv, p := a.(interface{ Raw() json.RawMessage })
	if b && p {
		out += fmt.Sprintf("B %s %s\n", bv.Raw(), pv.Raw())
	}
	if v, ok := a.(aotassert.V); ok {
		r := json.RawMessage("{}")
		e := v.Echo(r)
		bits := v.Bits(asn1.BitString{Bytes: []byte{7}, BitLength: 3})
		// The results are values of the program's types.
		_, isRaw := any(e).(json.RawMessage)
		_, isNum := any(v.Num("4")).(json.Number)
		valid := json.Valid(v.Echo(json.RawMessage(`{}`)))
		out += fmt.Sprintf("V %s %s %s %d %v %d %v %v %v\n", e, r, v.Num("4"), v.Enum(2), bits.Bytes, bits.BitLength, isRaw, isNum, valid)
	}

	// A value: the same type for the assertion, ==, a map key and a switch.
	x := aotassert.Enum()
	e, ok := x.(asn1.Enumerated)
	sw := ""
	switch x.(type) {
	case json.RawMessage, json.Number, asn1.BitString:
		sw = "other"
	case asn1.Enumerated:
		sw = "enum"
	}
	out += fmt.Sprintf("enum %v %d %v %v %d %s\n", ok, e, x == any(asn1.Enumerated(3)), x == any(asn1.Enumerated(4)),
		map[any]int{asn1.Enumerated(3): 1}[x], sw)
	x = aotassert.Num()
	n, ok := x.(json.Number)
	mk := map[any]int{x: 1}
	// A json.Number that the json of the program decoded.
	var dn any
	dec := json.NewDecoder(strings.NewReader("5"))
	dec.UseNumber()
	_ = dec.Decode(&dn)
	out += fmt.Sprintf("num %v %s %v %v %v %d %d\n", ok, n, x == any(json.Number("5")), x == aotassert.Num(), x == dn, mk[json.Number("5")], mk[dn])
	bits, ok := aotassert.Bits().(asn1.BitString)
	out += fmt.Sprintf("bits %v %d\n", ok, bits.BitLength)
	oid, ok := aotassert.OID().(asn1.ObjectIdentifier)
	out += fmt.Sprintf("oid %v %v\n", ok, oid)

	// A slice type and a pointer: the program writes the host's memory.
	r, ok := aotassert.Raw().(json.RawMessage)
	if ok {
		r[0] = 'Z'
	}
	out += fmt.Sprintf("raw %v %s %s\n", ok, r, aotassert.RawVal())
	rp, ok := aotassert.RawPtr().(*json.RawMessage)
	if ok {
		*rp = json.RawMessage("xyz")
	}
	rp2, _ := aotassert.RawPtr().(*json.RawMessage)
	out += fmt.Sprintf("rawptr %v %s %v\n", ok, aotassert.RawVal(), rp == rp2)
	l, ok := aotassert.RawList().([]json.RawMessage)
	out += fmt.Sprintf("list %v %d %s\n", ok, len(l), l)
	return out
}

// Refs asserts values of the host to types whose values cannot be converted
// to the type of the copy: maps, pointers, funcs and channels. With the
// host's json the assertions are true and the values are the host's, as in
// Go. With the copy they must be false, never a copy of the value.
func Refs() string {
	aotassert.Reset()
	out := ""
	m, ok := aotassert.Map().(map[string]json.RawMessage)
	out += fmt.Sprintf("map %v", ok)
	if ok {
		// one map: each side sees the writes of the other
		m["b"] = json.RawMessage("2")
		aotassert.SetMap("c", "3")
		m2 := aotassert.Map().(map[string]json.RawMessage)
		m2["d"] = json.RawMessage("4")
		out += fmt.Sprintf(" %d %d %d", aotassert.MapLen(), len(m), len(m2))
	}
	// The answer is the same for an empty map and for one with an entry.
	_, empty := aotassert.MapP().(map[string]*json.Decoder)
	aotassert.FillMapP()
	_, filled := aotassert.MapP().(map[string]*json.Decoder)
	out += fmt.Sprintf("\nmapp %v %v\n", empty, filled)

	_, dec := aotassert.Dec().(*json.Decoder)
	_, synErr := aotassert.SynErr().(*json.SyntaxError)
	_, pp := aotassert.RawPP().(**json.RawMessage)
	_, fn := aotassert.Fn().(func(json.RawMessage) bool)
	_, ch := aotassert.Ch().(chan json.RawMessage)
	out += fmt.Sprintf("dec %v synerr %v pp %v fn %v ch %v\n", dec, synErr, pp, fn, ch)

	// C has methods with such types: every method is called.
	c, ok := aotassert.NewA().(aotassert.C)
	out += fmt.Sprintf("C %v", ok)
	if ok {
		l := c.List()
		var v map[string]int
		err := c.Ptr().Decode(&v)
		seen := ""
		em := c.Each(func(r json.RawMessage) bool { seen = string(r); return json.Valid(r) })
		em["e"] = json.RawMessage("5")
		out += fmt.Sprintf(" %s %v %v %s %d %d", l, v, err, seen, len(em), aotassert.MapLen())
	}
	out += "\n"

	// A pointer of the host and a pointer of the program to the same
	// variable. With the copy the assertion to *json.RawMessage is true, but
	// the two pointers are not the same key of a map, so == is false too.
	hp := aotassert.RawPtr()
	rp, _ := hp.(*json.RawMessage)
	out += fmt.Sprintf("ptr %v %d", hp == any(rp), map[any]int{hp: 1}[hp])
	return out + "\n"
}

// Miss runs n times a type switch whose cases all fail on a value of the
// host of another type, and returns the number of matches (0).
func Miss(n int) int {
	x := aotassert.Enum()
	c := 0
	for i := 0; i < n; i++ {
		switch x.(type) {
		case json.RawMessage, json.Number, asn1.BitString, asn1.ObjectIdentifier:
			c++
		}
	}
	return c
}

// MissTwin runs n times an assertion of a value of the host to the type of
// the same name, which is false with the copy (*json.Decoder), and returns
// the number of matches.
func MissTwin(n int) int {
	x := aotassert.Dec()
	c := 0
	for i := 0; i < n; i++ {
		if _, ok := x.(*json.Decoder); ok {
			c++
		}
	}
	return c
}

// Hit runs n times an assertion of a value of the host that is true in
// every mode, and returns the number of matches (n).
func Hit(n int) int {
	x := aotassert.Enum()
	c := 0
	for i := 0; i < n; i++ {
		if _, ok := x.(asn1.Enumerated); ok {
			c++
		}
	}
	return c
}
