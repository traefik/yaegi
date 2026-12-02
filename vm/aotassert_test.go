package vm_test

import (
	"context"
	"reflect"
	"testing"

	_ "github.com/traefik/yaegi/v2/aot/all"
	"github.com/traefik/yaegi/v2/vm"
	"github.com/traefik/yaegi/v2/vm/testdata/aotassert"
)

const aotAssertPath = "github.com/traefik/yaegi/v2/vm/testdata/aotassert"

func init() {
	vm.RegisterNativePackage(&vm.Package{
		Path: aotAssertPath,
		Funcs: map[string]reflect.Value{
			"NewA":    reflect.ValueOf(aotassert.NewA),
			"Raw":     reflect.ValueOf(aotassert.Raw),
			"RawList": reflect.ValueOf(aotassert.RawList),
		},
		Types: map[string]reflect.Type{
			"A": reflect.TypeFor[aotassert.A](),
			"B": reflect.TypeFor[aotassert.B](),
			"C": reflect.TypeFor[aotassert.C](),
			"T": reflect.TypeFor[aotassert.T](),
		},
	})
}

// TestAOTAssertCopiedType asserts values of a native package of the host to
// types that name encoding/json (issue #1763). In AOT mode, the json of
// the program is the AOT copy, whose types are other reflect types than the
// host's: the assertions were false, where Go gives true.
func TestAOTAssertCopiedType(t *testing.T) {
	const want = "true true true 2 true 2 [3 4] 1"
	for _, aot := range []bool{false, true} {
		p, err := vm.Load(vm.Options{Dir: "..", AOT: aot,
			Modes: map[string]vm.Mode{aotAssertPath: vm.ModeNative}},
			"github.com/traefik/yaegi/v2/vm/testdata/aotassertplug")
		if err != nil {
			t.Fatal(err)
		}
		res, err := p.Call(context.Background(), "Check")
		if err != nil {
			t.Fatal(err)
		}
		got, _ := res[0].Interface()
		if got != want {
			t.Errorf("aot %v: got %q, want %q", aot, got, want)
		}
	}
}
