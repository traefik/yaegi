// Package aotassertcopy asserts values of the host package aotassert to
// types of encoding/xml and log/slog. A program that imports these packages
// uses AOT copies in every mode, so these cases have their own package:
// aotassertplug keeps the json of the host without AOT.
package aotassertcopy

import (
	"encoding/xml"
	"fmt"
	"io"
	"log/slog"

	"github.com/traefik/yaegi/v2/vm/testdata/aotassert"
)

// Name calls a method of the host whose result is a struct of the host's
// xml. The result is a value of the program's type: ==, a switch, the key
// of a map, and the same inside a struct and an array.
func Name() string {
	v, ok := aotassert.NewA().(aotassert.V)
	if !ok {
		return "not a V\n"
	}
	n := v.Name(xml.Name{Space: "a", Local: "b"})
	k := xml.Name{Space: "a", Local: "b!"}
	sw := "ne"
	switch n {
	case k:
		sw = "eq"
	}
	type holder struct{ N xml.Name }
	// The host takes the result back.
	back := v.Name(n)
	return fmt.Sprintf("name %v %v %v %d %s %v %v %v\n", n, n == k, any(n) == any(k), map[xml.Name]int{k: 1}[n], sw,
		holder{n} == holder{k}, [1]xml.Name{n} == [1]xml.Name{k}, back)
}

// Lev asserts a value of the host whose method Level returns the slog.Level
// of the host to the slog.Leveler of the copy. Native code of the copy
// cannot take the value as its slog.Leveler, so the assertion must be
// false: a true answer made slog.HandlerOptions panic.
func Lev() string {
	l, ok := aotassert.Lev().(slog.Leveler)
	out := fmt.Sprintf("lev %v", ok)
	if ok {
		h := slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: l})
		out += fmt.Sprintf(" %v %v", l.Level(), h.Enabled(nil, slog.LevelError))
	}
	// The method is still called through an interface of the program.
	if p, ok := aotassert.Lev().(interface{ Level() slog.Level }); ok {
		out += fmt.Sprintf(" %v", p.Level())
	}
	return out + "\n"
}
