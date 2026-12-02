// In a return statement or an assignment of several values, gc makes the
// calls first and reads the variables after them (#1762). The spec leaves
// this order open, but code depends on it: ulid.Parse of
// github.com/oklog/ulid/v2 is `return id, parse(..., &id)`.

package main

import "fmt"

type ID [4]byte

func set(p *ID) error { p[0] = 7; return nil }

// named result, array value
func named() (id ID, err error) { return id, set(&id) }

// unnamed result, local variable
func local() (ID, error) {
	var id ID
	return id, set(&id)
}

func bump(p *int) error { *p = 7; return nil }

func bumpN(p *int) int { *p += 10; return *p }

// plain int through a pointer
func scalar() (n int, err error) { return n, bump(&n) }

// the same shape in an assignment
func assign() ID {
	var id ID
	a, _ := id, set(&id)
	return a
}

// an assignment to variables that exist
func assignExisting() (int, int) {
	n, a, b := 1, 0, 0
	a, b = n, bumpN(&n)
	return a, b
}

// a var declaration
func declare() int {
	n := 1
	var a, _ = n, bumpN(&n)
	return a
}

var g int

func setg() int { g = 5; return 1 }

// a package variable
func global() (int, int) { return g, setg() }

// a field and a pointer
type T struct{ X int }

func setT(t *T) int { t.X = 3; return 1 }

func field() (int, int) {
	var t T
	return t.X, setT(&t)
}

func deref() (int, int) {
	n := 0
	p := &n
	return *p, bumpN(p)
}

// two calls keep their order, and the reads come after both
func twoCalls() (int, int, int) {
	n := 1
	return n, bumpN(&n), bumpN(&n)
}

// a value read in an earlier statement keeps its old value
func earlier() (int, error) {
	n := 1
	m := n
	return m, bump(&n)
}

// a call before the variable: the variable is read after it, as before
func callFirst() (error, int) {
	n := 1
	return bump(&n), n
}

// in a closure, and in a case of a switch
func closure() int {
	f := func() (int, error) {
		n := 0
		switch {
		case true:
			return n, bump(&n)
		}
		return -1, nil
	}
	n, _ := f()
	return n
}

// a value converted to an interface result
func iface() (any, error) {
	n := 0
	return n, bump(&n)
}

func main() {
	a, _ := named()
	b, _ := local()
	c, _ := scalar()
	d := assign()
	fmt.Println(a[0], b[0], c, d[0])
	fmt.Println(assignExisting())
	fmt.Println(declare())
	fmt.Println(global())
	fmt.Println(field())
	fmt.Println(deref())
	fmt.Println(twoCalls())
	fmt.Println(earlier())
	fmt.Println(callFirst())
	fmt.Println(closure())
	fmt.Println(iface())
}
