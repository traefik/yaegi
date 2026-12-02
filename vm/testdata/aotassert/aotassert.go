// Package aotassert is a package of the host (aotassert_test.go): its
// interfaces have methods that name types of a package that has an AOT
// copy (encoding/json), and T implements them.
package aotassert

import "encoding/json"

type A interface{ M() }

// B names json.RawMessage, a named type of a package with an AOT copy.
type B interface{ Raw() json.RawMessage }

// C names unnamed types built from types of the copy.
type C interface {
	List() []json.RawMessage
	Ptr() *json.Decoder
	Each(f func(json.RawMessage) bool) map[string]json.RawMessage
}

type T struct{}

func (T) M()                                                         {}
func (T) Raw() json.RawMessage                                       { return json.RawMessage("1") }
func (T) List() []json.RawMessage                                    { return nil }
func (T) Ptr() *json.Decoder                                         { return nil }
func (T) Each(func(json.RawMessage) bool) map[string]json.RawMessage { return nil }

// NewA returns a T as an A.
func NewA() A { return T{} }

// Raw returns a json.RawMessage of the host in an any.
func Raw() any { return json.RawMessage("2") }

// RawList returns a []json.RawMessage of the host in an any.
func RawList() any { return []json.RawMessage{json.RawMessage("3"), json.RawMessage("4")} }
