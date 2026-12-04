package vm

import (
	"context"
	"reflect"
	"testing"

	"github.com/traefik/yaegi/v2/vm/testdata/natarr"
	"github.com/traefik/yaegi/v2/vm/testdata/natarrplug"
)

const (
	natArrPath = "github.com/traefik/yaegi/v2/vm/testdata/natarr"
	natArrPlug = "github.com/traefik/yaegi/v2/vm/testdata/natarrplug"
)

func init() {
	RegisterNativePackage(&Package{
		Path: natArrPath,
		Funcs: map[string]reflect.Value{
			"Items": reflect.ValueOf(natarr.Items), "Item1": reflect.ValueOf(natarr.Item1),
			"Arr": reflect.ValueOf(natarr.Arr), "ByOwner": reflect.ValueOf(natarr.ByOwner),
			"PtrItems": reflect.ValueOf(natarr.PtrItems), "First": reflect.ValueOf(natarr.First),
		},
		Types: map[string]reflect.Type{
			"ID": reflect.TypeFor[natarr.ID](), "Small": reflect.TypeFor[natarr.Small](),
			"Item": reflect.TypeFor[natarr.Item](), "Inner": reflect.TypeFor[natarr.Inner](),
		},
	})
}

// TestNativeArrayField reads the array fields of native structs (issue
// #1770). Before the fix, a [16]byte field of an element of a native slice
// read with length 0.
func TestNativeArrayField(t *testing.T) {
	want := natarrplug.Report()
	for _, aot := range []bool{false, true} {
		opts := Options{Dir: "..", AOT: aot, Modes: map[string]Mode{natArrPath: ModeNative}}
		p, err := Load(opts, natArrPlug)
		if err != nil {
			t.Fatal(err)
		}
		res, err := p.Call(context.Background(), "Report")
		if err != nil {
			t.Fatalf("aot %v: %v", aot, err)
		}
		got, _ := res[0].Interface()
		if got != want {
			t.Errorf("aot %v:\n got %q\nwant %q", aot, got, want)
		}
	}
}
