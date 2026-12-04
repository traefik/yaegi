package vm_test

import (
	"context"
	"reflect"
	"testing"

	_ "github.com/traefik/yaegi/v2/aot/all"
	"github.com/traefik/yaegi/v2/vm"
	"github.com/traefik/yaegi/v2/vm/testdata/aotassert"
)

const (
	aotAssertPath = "github.com/traefik/yaegi/v2/vm/testdata/aotassert"
	aotAssertPlug = "github.com/traefik/yaegi/v2/vm/testdata/aotassertplug"
)

func init() {
	fs := map[string]reflect.Value{}
	for name, f := range map[string]any{
		"Reset": aotassert.Reset, "NewA": aotassert.NewA,
		"Raw": aotassert.Raw, "RawPtr": aotassert.RawPtr, "RawPP": aotassert.RawPP, "RawList": aotassert.RawList,
		"Map": aotassert.Map, "MapP": aotassert.MapP, "Enum": aotassert.Enum, "Num": aotassert.Num,
		"OID": aotassert.OID, "Bits": aotassert.Bits, "Dec": aotassert.Dec, "SynErr": aotassert.SynErr,
		"Fn": aotassert.Fn, "Ch": aotassert.Ch,
		"RawVal": aotassert.RawVal, "MapLen": aotassert.MapLen, "SetMap": aotassert.SetMap, "FillMapP": aotassert.FillMapP,
	} {
		fs[name] = reflect.ValueOf(f)
	}
	vm.RegisterNativePackage(&vm.Package{
		Path:  aotAssertPath,
		Funcs: fs,
		Types: map[string]reflect.Type{
			"A": reflect.TypeFor[aotassert.A](),
			"B": reflect.TypeFor[aotassert.B](),
			"C": reflect.TypeFor[aotassert.C](),
			"V": reflect.TypeFor[aotassert.V](),
			"T": reflect.TypeFor[aotassert.T](),
		},
	})
}

func loadAOTAssert(tb testing.TB, aot bool) *vm.Plugin {
	tb.Helper()
	p, err := vm.Load(vm.Options{Dir: "..", AOT: aot,
		Modes: map[string]vm.Mode{aotAssertPath: vm.ModeNative}}, aotAssertPlug)
	if err != nil {
		tb.Fatal(err)
	}
	return p
}

// TestAOTAssertCopiedType asserts values of a native package of the host to
// types that name encoding/json and encoding/asn1 (issue #1763). In AOT
// mode, the json of the program is the AOT copy, whose types are other
// reflect types than the host's: the assertions were false, where Go gives
// true.
//
// Values: the types whose values convert (a named type that is not a
// struct with fields of types of the copy, and a pointer to one) are one
// type for the program, in the assertion, in ==, as a map key and in the
// methods of an interface. The result is the one of Go in both modes.
//
// Refs: an unnamed map, func or channel type, a pointer to a pointer, and
// a pointer to a struct of the copy that does not convert (*json.Decoder)
// are still other types in AOT mode. The assertion is false there, as it
// was: a true answer would need a copy of the map (the writes of one side
// lost for the other), or would give a value that the copy cannot use. An
// interface with a method that names such a type (C) is not implemented.
func TestAOTAssertCopiedType(t *testing.T) {
	const values = `B 1 1
V [} [} 41 3 [7] 4 true true false
enum true 3 true false 1 enum
num true 5 true true true 1 1
bits true 8
oid true 1.2
raw true Zbc Zbc
rawptr true xyz true
list true 2 [3 4]
`
	refs := map[bool]string{
		false: `map true 4 4 4
mapp true true
dec true synerr true pp true fn true ch true
C true [3 4] map[a:1] <nil> 9 5 5
`,
		true: `map false
mapp false false
dec false synerr false pp false fn false ch false
C false
`,
	}
	for _, aot := range []bool{false, true} {
		p := loadAOTAssert(t, aot)
		for fn, want := range map[string]string{"Values": values, "Refs": refs[aot]} {
			res, err := p.Call(context.Background(), fn)
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := res[0].Interface(); got != want {
				t.Errorf("aot %v, %s: got\n%s\nwant\n%s", aot, fn, got, want)
			}
		}
	}
}

// BenchmarkAOTAssert measures type assertions on a value of the host in AOT
// mode: Miss is a type switch of four cases that all fail, MissTwin an
// assertion to the type of the same name of the copy that is false
// (*json.Decoder), Hit one that is true (asn1.Enumerated). A failed
// assertion must not pay for the comparison of the two types.
func BenchmarkAOTAssert(b *testing.B) {
	p := loadAOTAssert(b, true)
	for _, fn := range []string{"Miss", "MissTwin", "Hit"} {
		b.Run(fn, func(b *testing.B) {
			if _, err := p.Call(context.Background(), fn, b.N); err != nil {
				b.Fatal(err)
			}
		})
	}
}
