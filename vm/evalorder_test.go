package vm

import (
	"bytes"
	"context"
	"testing"
)

// evalOrderSrc returns the values of `return id, set(&id)` and of
// `a, _ := id, set(&id)`: gc makes the call first, then reads id (#1762).
const evalOrderSrc = `
type ID [4]byte

func set(p *ID) error { p[0] = 7; return nil }

func named() (id ID, err error) { return id, set(&id) }

func assign() ID {
	var id ID
	a, _ := id, set(&id)
	return a
}

func Order() int {
	a, _ := named()
	return int(a[0])*10 + int(assign()[0])
}
`

// TestEvalOrderLoad checks the order of gc with the default loader of Load
// (the command uses the go list loader, which testdata/gocompare checks).
func TestEvalOrderLoad(t *testing.T) {
	needSource(t)
	dir, pkg := writePlugin(t, "package p\n"+evalOrderSrc)
	p, err := Load(Options{Dir: dir}, pkg)
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Call(context.Background(), "Order")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := res[0].Interface(); err != nil || got != 77 {
		t.Fatalf("Order() = %v (%v), want 77", got, err)
	}
}

// TestEvalOrderSession checks the order of gc in a session.
func TestEvalOrderSession(t *testing.T) {
	var out bytes.Buffer
	s := evalSession(t, &out)
	if _, err := s.Eval(context.Background(), evalOrderSrc); err != nil {
		t.Fatal(err)
	}
	if got := evalValues(t, s, "Order()"); got != "77" {
		t.Fatalf("Order() = %s, want 77", got)
	}
}
