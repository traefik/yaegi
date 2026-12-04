package vm

import (
	"bytes"
	"context"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"go/types"
	"strconv"
	"strings"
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

func bump(p *int) int { *p += 10; return *p }

// a spec of a var group uses a variable of a spec before it, and the calls
// of the specs keep their order
func Group() int {
	n := 1
	var (
		p    = &n
		x    = bump(p)
		a, b = n, bump(p)
	)
	return x*10000 + a*100 + b
}

// the init statements, and a label that a goto names
func Inits() int {
	n, r, loops := 1, 0, 0
	if a, _ := n, bump(&n); a == 11 {
		r++
	}
	for a, _ := n, bump(&n); a == 21 && r == 1; a++ {
		r++
	}
	switch a, _ := n, bump(&n); a {
	case 31:
		r++
	}
	if r != 3 {
		return -1
	}
L:
	r, _ = n, bump(&n)
	if loops++; loops < 2 {
		goto L
	}
	return r
}

// the operands on the left
func Left() int {
	var arr [4]int
	m := map[int]int{}
	i, a, b := 0, 0, 0
	p := &a
	var x int
	arr[i], x = 1, func(q *int) int { *q = 3; return 1 }(&i)
	m[i], x = x, func(q *int) int { *q = 2; return 1 }(&i)
	*p, x = x, func(q **int) int { *q = &b; return 1 }(&p)
	return arr[3]*1000 + m[2]*100 + b*10 + a
}

// the values that gc evaluates before the call
func Early() int {
	s := []int{1, 2, 3}
	grow := func(p *[]int) int { *p = append(*p, 4, 5, 6); return 1 }
	l, _ := len(s), grow(&s)
	t, _ := s[1:], grow(&s)
	ok := false
	a, _ := ok || len(t) == 99, func(p *bool) int { *p = true; return 1 }(&ok)
	r := l*10 + len(t)
	if a {
		r = -1
	}
	return r
}
`

// evalOrderWant are the functions of evalOrderSrc and their results with gc.
var evalOrderWant = []struct {
	fn   string
	want int
}{
	{"Order", 77}, {"Group", 112121}, {"Inits", 51}, {"Left", 1110}, {"Early", 35},
}

// TestEvalOrderLoad checks the order of gc with the default loader of Load
// (the command uses the go list loader, which testdata/gocompare checks).
func TestEvalOrderLoad(t *testing.T) {
	needSource(t)
	dir, pkg := writePlugin(t, "package p\n"+evalOrderSrc)
	p, err := Load(Options{Dir: dir}, pkg)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range evalOrderWant {
		res, err := p.Call(context.Background(), c.fn)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := res[0].Interface(); err != nil || got != c.want {
			t.Errorf("%s() = %v (%v), want %d", c.fn, got, err, c.want)
		}
	}
}

// TestEvalOrderSession checks the order of gc in a session.
func TestEvalOrderSession(t *testing.T) {
	var out bytes.Buffer
	s := evalSession(t, &out)
	if _, err := s.Eval(context.Background(), evalOrderSrc); err != nil {
		t.Fatal(err)
	}
	for _, c := range evalOrderWant {
		if got, want := evalValues(t, s, c.fn+"()"), strconv.Itoa(c.want); got != want {
			t.Errorf("%s() = %s, want %s", c.fn, got, want)
		}
	}
}

// evalOrderDecls are the declarations that the bodies of TestOrderCalls use.
const evalOrderDecls = `package p

type T struct{ X int }
// Big is converted to an interface by address on every platform: two int
// are one word of 64 bits on a 32-bit platform.
type Big struct{ A, B, C int }

var g int

func f(p *int) int
func h(pp **T) int
func two() (int, int)
`

// TestOrderCalls checks the statements that orderCalls rewrites, and the
// ones that it must leave as they are: gc evaluates their values before the
// calls (each one was compared with gc), or the rewrite would not be exact.
// The new variables are written ord1, ord2...
func TestOrderCalls(t *testing.T) {
	const same = ""
	for _, c := range []struct{ body, want string }{
		// Rewritten.
		{"n := 1; a, b := n, f(&n); _, _ = a, b",
			"n := 1; ord1 := f(&n); a, b := n, ord1; _, _ = a, b"},
		{"n := 1; var ( p = &n; a, b = n, f(p) ); _, _ = a, b",
			"n := 1; var p = &n; ord1 := f(p); var a, b = n, ord1; _, _ = a, b"},
		{"n := 1; var ( x = f(&n); a, b = n, f(&n); c int ); _, _, _, _ = x, a, b, c",
			"n := 1; var x = f(&n); ord1 := f(&n); var a, b = n, ord1; var c int; _, _, _, _ = x, a, b, c"},
		{"n := 1; if a, b := n, f(&n); a > b { }",
			"n := 1; ord1 := f(&n); if a, b := n, ord1; a > b { }"},
		{"n := 1; if n > 1 { } else if a, b := n, f(&n); a > b { }",
			"n := 1; if n > 1 { } else { ord1 := f(&n); if a, b := n, ord1; a > b { } }"},
		{"n := 1; for a, b := n, f(&n); a > b; { }",
			"n := 1; ord1 := f(&n); for a, b := n, ord1; a > b; { }"},
		{"n := 1; switch a, b := n, f(&n); { case a > b: }",
			"n := 1; ord1 := f(&n); switch a, b := n, ord1; { case a > b: }"},
		{"n := 1; var x any; switch a, b := n, f(&n); x.(type) { case int: _, _ = a, b }",
			"n := 1; var x any; ord1 := f(&n); switch a, b := n, ord1; x.(type) { case int: _, _ = a, b }"},
		{"n, a := 1, 0; L: a, _ = n, f(&n); if a > 0 { goto L }",
			"n, a := 1, 0; L: ord1 := f(&n); a, _ = n, ord1; if a > 0 { goto L }"},
		{"n := 1; L: for a, b := n, f(&n); a > b; { continue L }",
			"n := 1; ord1 := f(&n); L: for a, b := n, ord1; a > b; { continue L }"},
		{"var arr [4]int; i, x := 0, 0; arr[i], x = 1, f(&i); _ = x",
			"var arr [4]int; i, x := 0, 0; ord1 := f(&i); arr[i], x = 1, ord1; _ = x"},
		{"p := &T{}; x := 0; x, p.X = f(&x), 1",
			"p := &T{}; x := 0; ord1 := f(&x); x, p.X = ord1, 1"},
		{"m := map[string]int{}; k, x := \"\", 0; m[k], x = 1, f(&x)",
			"m := map[string]int{}; k, x := \"\", 0; ord1 := f(&x); m[k], x = 1, ord1"},
		{"n := 1; a, b, c := Big{n, n, 0}, f(&n), []int{n}; _, _, _ = a, b, c",
			"n := 1; ord1 := f(&n); a, b, c := Big{n, n, 0}, ord1, []int{n}; _, _, _ = a, b, c"},
		{"b := Big{}; var x any; x, b.A = b, f(&b.A); _ = x",
			"b := Big{}; var x any; ord1 := f(&b.A); x, b.A = b, ord1; _ = x"},
		{"x, n := any(nil), 1; x, n = n+1, f(&n); _ = x",
			"x, n := any(nil), 1; ord1 := f(&n); x, n = n+1, ord1; _ = x"},
		// A struct of one word is compared with an interface by value.
		{"n := 1; var x any = T{1}; a, b := x == T{n}, f(&n); _, _ = a, b",
			"n := 1; var x any = T{1}; ord1 := f(&n); a, b := x == T{n}, ord1; _, _ = a, b"},
		{"b := Big{}; ok, n := false, 0; ok, n = b == Big{1, 2, 0}, f(&b.A); _ = ok",
			"b := Big{}; ok, n := false, 0; ord1 := f(&b.A); ok, n = b == Big{1, 2, 0}, ord1; _ = ok"},
		{"func() (any, int) { return g, f(&g) }()",
			"func() (any, int) { ord1 := f(&g); return g, ord1 }()"},
		// Left as they are: no read before a call.
		{"n := 1; a, b := f(&n), n; _, _ = a, b", same},
		{"n := 1; a, b := 1, f(&n); _, _ = a, b", same},
		{"a, b := two(); _, _ = a, b", same},
		// gc evaluates the value before the call.
		{"n, t := 1, false; a, b := t && n > 0, f(&n); _, _ = a, b", same},
		{"n, t := 1, false; a, b := t || n > 0, f(&n); _, _ = a, b", same},
		{"n, s := 1, []int{1}; a, b := s[n:], f(&n); _, _ = a, b", same},
		{"n, s := 1, []int{1}; a, b := s[0:1:n], f(&n); _, _ = a, b", same},
		{"n, s := 1, \"s\"; a, b := s[n:], f(&n); _, _ = a, b", same},
		{"n, p := 1, &[4]int{}; a, b := p[:], f(&n); _, _ = a, b", same},
		{"n, s := 1, []int{1}; a, b := append(s, n), f(&n); _, _ = a, b", same},
		{"n, s := 1, []int{1}; a, b := len(s), f(&n); _, _ = a, b", same},
		{"n, s := 1, []int{1}; a, b := cap(s), f(&n); _, _ = a, b", same},
		{"n := 1; a, b := min(n, 2), f(&n); _, _ = a, b", same},
		{"n := 1; a, b := max(n, 2), f(&n); _, _ = a, b", same},
		{"n, c := 1, 1i; a, b := real(c), f(&n); _, _ = a, b", same},
		{"n, c := 1, 1i; a, b := imag(c), f(&n); _, _ = a, b", same},
		{"n, x := 1.5, 0; a, b := complex(n, n), f(&x); _, _ = a, b", same},
		{"n := 1; a, b := make([]int, n), f(&n); _, _ = a, b", same},
		{"n := 1; var x any = n; a, b := x.(int), f(&n); _, _ = a, b", same},
		{"n, s := 1, \"s\"; a, b := []byte(s), f(&n); _, _ = a, b", same},
		{"n, s := 1, \"s\"; a, b := []rune(s), f(&n); _, _ = a, b", same},
		{"n := 1; a, b := map[int]int{n: n}, f(&n); _, _ = a, b", same},
		{"n, m := 1, map[int]int{}; a, b := m[n], f(&n); _, _ = a, b", same},
		{"n, c := 1, make(chan int); a, b := <-c, f(&n); _, _ = a, b", same},
		{"n := 1; a, b := []int{n, len(\"s\"[n:])}, f(&n); _, _ = a, b", same},
		// gc copies the operand of a conversion to an interface, of a
		// comparison of structs, and the key of a map, when it is not in
		// memory.
		{"x, n := any(nil), 1; x, n = Big{n, n, 0}, f(&n); _ = x", same},
		{"x, n := any(nil), 1; x, n = n == 1, f(&n); _ = x", same},
		{"x, n := any(nil), 1; x, n = int8(n), f(&n); _ = x", same},
		{"x, n := any(nil), 1; x, n = &T{n}, f(&n); _ = x", same},
		{"n := 1; a, b := []any{Big{n, n, 0}}, f(&n); _, _ = a, b", same},
		{"n := 1; a, b := any(Big{n, n, 0}), f(&n); _, _ = a, b", same},
		{"func() (any, int) { n := 1; return Big{n, n, 0}, f(&n) }()", same},
		{"b, n := Big{}, 1; a, c := b == Big{n, 2, 0}, f(&n); _, _ = a, c", same},
		{"b, n := Big{}, 1; var x any = b; a, c := x == Big{n, 2, 0}, f(&n); _, _ = a, c", same},
		{"b, n := Big{}, 1; var x any; x, n = b, func() int { b.A = 1; return 1 }(); _ = x", same},
		{"b, n := Big{}, 1; ok := false; ok, n = b == Big{1, 2, 0}, func() int { b.A = 1; return 1 }(); _ = ok", same},
		{"m := map[Big]int{}; n, x := 1, 0; m[Big{n, n, 0}], x = 1, f(&n); _ = x", same},
		// gc copies at once a key that a fast function gets as an integer,
		// and any expression with a large element.
		{"m := map[[4]byte]int{}; k, x := [4]byte{}, 0; m[k], x = 1, f(&x)", same},
		{"m := map[struct{ S string }]int{}; k, x := struct{ S string }{}, 0; m[k], x = 1, f(&x)", same},
		{"m := map[int][129]byte{}; n, x := 1, 0; m[n+1], x = [129]byte{}, f(&n); _ = x", same},
		{"m := map[any]int{}; n, x := 1, 0; m[n], x = 1, f(&n); _ = x", same},
		// A method value binds its receiver, a call on the left.
		{"n, t := 1, T{}; a, b := t.M, f(&n); _, _ = a, b", same},
		{"n, x := 1, 0; *ptr(), x = n, f(&n); _ = x", same},
		// The post statement of a for, a label of a for that a goto names.
		{"n, a := 1, 0; for ; a < 1; a, n = n, f(&n) { }", same},
		{"n := 1; L: for a, b := n, f(&n); a > b; { goto L }", same},
	} {
		wrap := func(body string) string {
			return evalOrderDecls + "func (T) M() {}\nfunc ptr() *int\nfunc _() {\n" + body + "\n}\n"
		}
		got := strings.ReplaceAll(orderCallsSrc(t, wrap(c.body), true), "ord·", "ord")
		want := c.want
		if want == same {
			want = c.body
		}
		if want := orderCallsSrc(t, wrap(want), false); got != want {
			t.Errorf("%s\ngot:\n%s\nwant:\n%s", c.body, got, want)
		}
	}
}

// orderCallsSrc returns the last function of src, after orderCalls when
// order is set, as go/printer writes it, on one line.
func orderCallsSrc(t *testing.T, src string, order bool) string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatalf("%v\n%s", err, src)
	}
	if order {
		info := &types.Info{
			Types:      map[ast.Expr]types.TypeAndValue{},
			Defs:       map[*ast.Ident]types.Object{},
			Uses:       map[*ast.Ident]types.Object{},
			Selections: map[*ast.SelectorExpr]*types.Selection{},
			Instances:  map[*ast.Ident]types.Instance{},
			Implicits:  map[ast.Node]types.Object{},
		}
		conf := types.Config{Error: func(err error) {
			if !strings.Contains(err.Error(), "declared and not used") {
				t.Fatalf("%v\n%s", err, src)
			}
		}}
		tp, _ := conf.Check("p", fset, []*ast.File{f}, info)
		orderCalls(tp, []*ast.File{f}, info)
	}
	var b strings.Builder
	if err := printer.Fprint(&b, token.NewFileSet(), f.Decls[len(f.Decls)-1]); err != nil {
		t.Fatal(err)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
