// Package aotassertplug asserts values of the host package aotassert to
// types that name encoding/json, which is an AOT copy in AOT mode.
package aotassertplug

import (
	"encoding/json"
	"fmt"

	"github.com/traefik/yaegi/v2/vm/testdata/aotassert"
)

func Check() string {
	a := aotassert.NewA()
	bv, b := a.(aotassert.B)
	_, c := a.(aotassert.C)
	r, raw := aotassert.Raw().(json.RawMessage)
	l, list := aotassert.RawList().([]json.RawMessage)
	var got json.RawMessage
	if b {
		got = bv.Raw()
	}
	return fmt.Sprintf("%v %v %v %s %v %d %s %s", b, c, raw, r, list, len(l), l, got)
}
