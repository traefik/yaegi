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

// The specs of a var group keep their order: a call can use a variable of
// a spec before it, and the calls of two specs are made in their order.
func varGroupUse() (int, int) {
	n := 1
	var (
		p    = &n
		a, b = n, bumpN(p)
	)
	return a, b
}

var trace []string

func tr(s string, p *int) int { trace = append(trace, s); *p += 10; return *p }

func varGroupOrder() (int, int, int, []string) {
	trace = nil
	n := 1
	var (
		x    = tr("h", &n)
		a, b = n, tr("f", &n)
	)
	return x, a, b, trace
}

func varGroupTwo() (int, int, int, int, []string) {
	trace = nil
	n := 1
	var (
		a, b = n, tr("f", &n)
		c, d = n, tr("g", &n)
	)
	return a, b, c, d, trace
}

// a name of the group that hides the variable of the call
func varGroupShadow() (int, int, int) {
	n := 1
	{
		var (
			n, m = n, bumpN(&n)
			o    = n
		)
		return n, m, o
	}
}

// The values that gc evaluates at their place, before a later call.

func setB(p *bool) error       { *p = true; return nil }
func setS(p *[]int) error      { *p = []int{9, 9, 9, 9}; return nil }
func setStr(p *string) error   { *p = "newer"; return nil }
func setAny(p *any) error      { *p = 42; return nil }
func setC(p *complex128) error { *p = 5 + 6i; return nil }
func setArr(pp **ID) error     { *pp = &ID{5, 5, 5, 5}; return nil }

func andAnd() (bool, error) { a, t := false, true; return a && t, setB(&a) }
func orOr() (bool, error)   { a, f := false, false; return a || f, setB(&a) }
func slice() ([]int, error) { s := []int{1, 2, 3}; return s[1:], setS(&s) }
func slice3() ([]int, error) {
	s := []int{1, 2}
	return s[0:1:1], setS(&s)
}
func sliceIndex() ([]int, int) { s := []int{1, 2, 3}; n := 1; return s[n:], bumpN(&n) }
func sliceStr() (string, error) {
	s := "old"
	return s[1:], setStr(&s)
}
func sliceArr() ([]byte, error) { p := &ID{1}; return p[:], setArr(&p) }
func appendS() ([]int, error)   { s := []int{1, 2, 3}; return append(s, 4), setS(&s) }
func lenS() (int, error)        { s := []int{1}; return len(s), setS(&s) }
func lenStr() (int, error)      { s := "old"; return len(s), setStr(&s) }
func capS() (int, error)        { s := []int{1}; return cap(s), setS(&s) }
func minN() (int, int)          { n := 1; return min(n, 100), bumpN(&n) }
func maxN() (int, int)          { n := 1; return max(n, 0), bumpN(&n) }
func realC() (float64, error)   { c := 1 + 2i; return real(c), setC(&c) }
func imagC() (float64, error)   { c := 1 + 2i; return imag(c), setC(&c) }
func assertInt() (int, error)   { var x any = 1; return x.(int), setAny(&x) }
func assertOK() (int, error) {
	var x any = 1
	v, _ := x.(int)
	return v, setAny(&x)
}
func bytesOf() ([]byte, error)   { s := "old"; return []byte(s), setStr(&s) }
func runesOf() ([]rune, error)   { s := "old"; return []rune(s), setStr(&s) }
func mapLit() (map[int]int, int) { n := 1; return map[int]int{n: n}, bumpN(&n) }
func litToAny() (any, int)       { n := 1; return T{n}, bumpN(&n) }
func pairToAny() (any, int)      { n := 1; return [2]int{n, n}, bumpN(&n) }
func boolToAny() (any, int)      { n := 1; return n == 1, bumpN(&n) }
func byteToAny() (any, int)      { n := 1; return int8(n), bumpN(&n) }
func ptrToAny() (any, int)       { n := 1; return &T{n}, bumpN(&n) }
func cmpLit() (bool, int)        { n := 1; t := Pair{1, 2}; return t == Pair{n, 2}, bumpN(&n) }
func anyCmpLit() (bool, int)     { n := 1; var x any = Pair{1, 2}; return x == Pair{n, 2}, bumpN(&n) }
func anySlice() ([]any, int)     { n := 1; return []any{Pair{n, n}}, bumpN(&n) }

// The conversion to an interface is by value for 8 bytes aligned as a
// uint64: Pair on a 32-bit platform, not Pair32 on a 64-bit platform.
type Pair32 struct{ A, B int32 }

func pair32ToAny() (any, int) { n := 1; return Pair32{int32(n), 2}, bumpN(&n) }
func anyCmpWord() (bool, int) { n := 1; var x any = T{1}; return x == T{n}, bumpN(&n) }
func wordCmpAny() (bool, int) { n := 1; var x any = T{1}; return T{n} == x, bumpN(&n) }
func anyCmpArr() (bool, int)  { n := 1; var x any = [2]int{1, 2}; return x == [2]int{n, 2}, bumpN(&n) }
func ptrAny(p *T) any         { return p.X }
func derefToAny() (any, int)  { n := 1; return ptrAny(&T{n}), bumpN(&n) }
func recvFirst(c chan int) (int, int) {
	n := 1
	c <- n
	return <-c, bumpN(&n)
}

type Pair struct{ A, B int }

// The values that gc reads after the calls.

func setPair(p *Pair) int { *p = Pair{7, 8}; return 1 }
func setF(p *float64) int { *p = 7.5; return 1 }
func setTP(pp **T) int    { *pp = &T{9}; return 1 }

func arith() (int, int)       { n := 1; return (n+1)*3 - n/1, bumpN(&n) }
func shift() (int, int)       { n := 1; return 1 << n, bumpN(&n) }
func compare() (bool, int)    { n := 1; return n == 1, bumpN(&n) }
func not() (bool, error)      { b := false; return !b, setB(&b) }
func neg() (int, int)         { n := 1; return -n ^ n, bumpN(&n) }
func concat() (string, error) { s := "old"; return s + "x", setStr(&s) }
func strEq() (bool, error)    { s := "old"; return s == "old", setStr(&s) }
func index() (int, error)     { s := []int{1}; return s[0], setS(&s) }
func indexVar() (int, int)    { s := make([]int, 20); s[11] = 5; n := 1; return s[n], bumpN(&n) }
func indexStr() (byte, error) { s := "old"; return s[0], setStr(&s) }
func ptrField() (int, int)    { p := &T{1}; return p.X, setTP(&p) }
func addrField() (*int, int)  { p := &T{1}; return &p.X, setTP(&p) }
func conv() (float64, int)    { n := 1; return float64(n), bumpN(&n) }
func convInt() (int, int)     { f := 1.5; return int(f), setF(&f) }
func toStr() (string, error)  { s := []int{1}; b := []byte("old"); return string(b[:len(s)]), setS(&s) }
func bytesStr() (string, int) {
	b := []byte("old")
	return string(b), func(p *[]byte) int { *p = []byte("new"); return 1 }(&b)
}
func toArr() ([1]int, error)  { s := []int{1}; return [1]int(s), setS(&s) }
func structLit() (Pair, int)  { n := 1; return Pair{n, 2}, bumpN(&n) }
func pairLit() (Pair, int)    { n := 1; return Pair{A: n, B: n + 1}, bumpN(&n) }
func arrLit() ([2]int, int)   { n := 1; return [2]int{1: n}, bumpN(&n) }
func sliceLit() ([]int, int)  { n := 1; return []int{n, n}, bumpN(&n) }
func ptrLit() (*Pair, int)    { n := 1; return &Pair{n, n}, bumpN(&n) }
func nestLit() ([]*Pair, int) { n := 1; return []*Pair{{n, n}}, bumpN(&n) }
func funcLit() (func() int, int) {
	n := 1
	return func() int { return n }, bumpN(&n)
}
func pairAny() (any, int)     { p := Pair{1, 2}; return p, setPair(&p) }
func pairAnyConv() (any, int) { p := Pair{1, 2}; return any(p), setPair(&p) }
func pairEq() (bool, int)     { p := Pair{1, 2}; return p == Pair{1, 2}, setPair(&p) }
func intAny() (any, int)      { n := 1; return n + 1, bumpN(&n) }
func strAny() (any, error)    { s := "old"; return s + "x", setStr(&s) }
func oneAny() (any, int)      { n := 1; return T{n}.X, bumpN(&n) }
func anyAny() (any, error)    { var x any; return x, setAny(&x) }
func three() (int, int, int)  { n := 1; var a, b, c int; a, b, c = n, bumpN(&n), n; return a, b, c }

func gset[V any](p *V, v V) int        { *p = v; return 1 }
func generic[V any](v V) (V, int)      { var z V; return z, gset(&z, v) }
func genericAny[V any](v V) (any, int) { var z V; return z, gset(&z, v) }

// The panics: of a value that gc reads after the calls, after them; of a
// value that it evaluates at its place, before them.
func panics(name string, f func()) {
	defer func() { fmt.Println(name, recover() != nil, trace) }()
	trace = nil
	f()
}

func allPanics() {
	n := 0
	var s []int
	var p *int
	var x any = "s"
	z := 0
	panics("index", func() { _, _ = s[3], tr("called", &n) })
	panics("divide", func() { _, _ = 1/z, tr("called", &n) })
	panics("nil", func() { _, _ = *p, tr("called", &n) })
	panics("slice", func() { _, _ = s[3:], tr("called", &n) })
	panics("assert", func() { _, _ = x.(int), tr("called", &n) })
	panics("left index", func() { var v int; s[3], v = 1, tr("called", &n); _ = v })
	panics("left nil", func() { var v int; *p, v = 1, tr("called", &n); _ = v })
	panics("return", func() { func() (int, int) { return s[3], tr("called", &n) }() })
}

// The init statement of an if, for or switch.

func ifInit() int {
	n := 1
	if a, _ := n, bumpN(&n); a > 1 {
		return a
	}
	return -1
}

func elseIfInit(c bool) (int, int) {
	n := 1
	if c {
		return 0, n
	} else if a, _ := n, bumpN(&n); a > 1 {
		return a, n
	} else if b, _ := n, bumpN(&n); b > 0 {
		return a + b, n
	}
	return -1, n
}

func forInit() (int, int) {
	n, sum := 1, 0
	for a, i := n, bumpN(&n); i < 14; i++ {
		sum += a
	}
	return sum, n
}

func switchInit() int {
	n := 1
	switch a, _ := n, bumpN(&n); {
	case a > 1:
		return a
	}
	return -1
}

func typeSwitchInit() int {
	n := 1
	var x any = 1
	switch a, _ := n, bumpN(&n); v := x.(type) {
	case int:
		return a + v
	}
	return -1
}

// the names of the init statement hide the variables of the calls
func initShadow() (int, int) {
	n := 1
	if n, m := n, bumpN(&n); m > 0 {
		return n, m
	}
	return -1, -1
}

// Labels: a goto makes the calls again, break and continue keep their
// statement.

func labelGoto() (int, int) {
	n, a, loops := 1, 0, 0
L:
	a, _ = n, bumpN(&n)
	if loops++; loops < 3 {
		goto L
	}
	return a, n
}

func labelFor() (int, int) {
	n, sum := 1, 0
L:
	for a, i := n, bumpN(&n); i < 14; i++ {
		for j := 0; j < 3; j++ {
			if j == 1 {
				continue L
			}
			if i == 13 {
				break L
			}
			sum += a
		}
	}
	return sum, n
}

func labelSwitch() int {
	n := 1
L:
	switch a, _ := n, bumpN(&n); {
	default:
		if a > 1 {
			n = a * 2
			break L
		}
		n = -1
	}
	return n
}

func labelIf() (int, int) {
	n, loops := 1, 0
L:
	if a, _ := n, bumpN(&n); a > 0 {
		if loops++; loops < 2 {
			goto L
		}
		return a, n
	}
	return -1, n
}

// The operands on the left are read after the calls.

func setI(p *int) int           { *p = 7; return 1 }
func setP(pp **int, q *int) int { *pp = q; return 5 }
func setK(p *string) int        { *p = "new"; return 1 }

func leftDeref() (int, int) {
	a, b := 0, 0
	p := &a
	var x int
	*p, x = 1, setP(&p, &b)
	return a, b + x - 5
}

func leftIndex() ([8]int, int) {
	var arr [8]int
	i := 0
	var x int
	arr[i], x = 1, setI(&i)
	return arr, i + x
}

func leftSlice() ([]int, []int) {
	s := []int{0}
	old := s
	var x error
	s[0], x = 1, setS(&s)
	_ = x
	return old, s
}

func leftMap() (map[int]int, map[string]int) {
	m, ms := map[int]int{}, map[string]int{}
	k, ks := 0, "old"
	var x int
	m[k], x = 1, setI(&k)
	ms[ks], x = x, setK(&ks)
	return m, ms
}

func leftField() (T, T) {
	var a, b T
	p := &a
	var x int
	p.X, x = 1, setTP(&p)
	b = *p
	return a, T{b.X + x}
}

func leftCallFirst() [8]int {
	var arr [8]int
	i := 0
	var x int
	x, arr[i] = setI(&i), 1
	arr[0] = x
	return arr
}

func leftBoth() [8]int {
	var arr [8]int
	i := 0
	var x int
	arr[i], x = i+1, setI(&i)
	arr[0] = x
	return arr
}

// a key that gc copies before the call
// The key of a map on the left. gc copies at once a struct or an array
// that a fast function of the runtime gets as an integer or a string, and
// any key that is not a variable in memory when the runtime gets its
// address (no fast function: a large element, or another kind of key).
type (
	key4   [4]byte
	key8   [8]byte
	keyS   struct{ S string }
	keyP   struct{ P *int }
	key3   [3]int
	bigRec struct {
		Name string
		Data [17]int
	}
	chanKey chan int
)

func setKey4(p *key4) int         { p[0] = 5; return 1 }
func setKey8(p *key8) int         { p[0] = 5; return 1 }
func setKey32(p *Pair32) int      { p.A = 5; return 1 }
func setKeyS(p *keyS) int         { p.S = "new"; return 1 }
func setKeyP(p *keyP, q *int) int { p.P = q; return 1 }
func setKey3(p *key3) int         { p[0] = 5; return 1 }
func setKeyT(p *T) int            { p.X = 5; return 1 }
func setKeyF(p *float64) int      { *p = 5; return 1 }

func leftMapFast() string {
	var x int
	m4, k4 := map[key4]int{}, key4{}
	m4[k4], x = 1, setKey4(&k4)
	m8, k8 := map[key8]int{}, key8{}
	m8[k8], x = 1, setKey8(&k8)
	m32, k32 := map[Pair32]int{}, Pair32{}
	m32[k32], x = 1, setKey32(&k32)
	ms, ks := map[keyS]int{}, keyS{"old"}
	ms[ks], x = 1, setKeyS(&ks)
	mt, kt := map[T]int{}, T{}
	mt[kt], x = 1, setKeyT(&kt)
	_ = x
	return fmt.Sprint(m4, m8, m32, ms, mt)
}

func leftMapPtr() (bool, bool) {
	var x int
	a, b := 1, 2
	mp, kp := map[keyP]int{}, keyP{&a}
	mp[kp], x = 1, setKeyP(&kp, &b)
	_, okA := mp[keyP{&a}]
	c1, c2 := make(chan int), make(chan int)
	mc, c := map[chanKey]int{}, c1
	mc[chanKey(c)], x = 1, func(p *chan int) int { *p = c2; return 1 }(&c)
	_, ok1 := mc[c1]
	_ = x
	return okA, ok1
}

func leftMapSlow() string {
	var x int
	m3, k3 := map[key3]int{}, key3{}
	m3[k3], x = 1, setKey3(&k3)
	mf, kf := map[float64]int{}, 1.0
	mf[kf], x = 1, setKeyF(&kf)
	mf[kf+1], x = 2, setKeyF(&kf)
	_ = x
	return fmt.Sprint(m3, mf)
}

func leftMapBigElem() string {
	var x int
	ms, s := map[string]bigRec{}, "old"
	ms["id:"+s], x = bigRec{}, func(p *string) int { *p = "new"; return 1 }(&s)
	mi, k := map[int][129]byte{}, 0
	mi[k+1], x = [129]byte{}, bumpN(&k)
	mj, j := map[int][128]byte{}, 0
	mj[j+1], x = [128]byte{}, bumpN(&j)
	var keys []any
	for key := range ms {
		keys = append(keys, key)
	}
	for key := range mi {
		keys = append(keys, key)
	}
	for key := range mj {
		keys = append(keys, key)
	}
	_ = x
	return fmt.Sprint(keys)
}

// A key of the type of a type parameter is left as it is: gc reads it
// before the call for a key4 and after it for an int.
func leftMapGen[K comparable](k K, set func(*K) int) map[K]int {
	m := map[K]int{}
	var x int
	m[k], x = 1, set(&k)
	_ = x
	return m
}

func leftMapLit() map[Pair]int {
	m := map[Pair]int{}
	n := 1
	var x int
	m[Pair{n, 2}], x = 1, bumpN(&n)
	_ = x
	return m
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
	fmt.Println(varGroupUse())
	fmt.Println(varGroupOrder())
	fmt.Println(varGroupTwo())
	fmt.Println(varGroupShadow())
	fmt.Println(andAnd())
	fmt.Println(orOr())
	fmt.Println(slice())
	fmt.Println(slice3())
	fmt.Println(sliceIndex())
	fmt.Println(sliceStr())
	fmt.Println(sliceArr())
	fmt.Println(appendS())
	fmt.Println(lenS())
	fmt.Println(lenStr())
	fmt.Println(capS())
	fmt.Println(minN())
	fmt.Println(maxN())
	fmt.Println(realC())
	fmt.Println(imagC())
	fmt.Println(assertInt())
	fmt.Println(assertOK())
	fmt.Println(bytesOf())
	fmt.Println(runesOf())
	fmt.Println(mapLit())
	fmt.Println(litToAny())
	fmt.Println(pairToAny())
	fmt.Println(boolToAny())
	fmt.Println(byteToAny())
	pa, pn := ptrToAny()
	fmt.Println(pa.(*T).X, pn)
	fmt.Println(cmpLit())
	fmt.Println(anyCmpLit())
	fmt.Println(anySlice())
	fmt.Println(pair32ToAny())
	fmt.Println(anyCmpWord())
	fmt.Println(wordCmpAny())
	fmt.Println(anyCmpArr())
	fmt.Println(derefToAny())
	fmt.Println(recvFirst(make(chan int, 1)))
	fmt.Println(arith())
	fmt.Println(shift())
	fmt.Println(compare())
	fmt.Println(not())
	fmt.Println(neg())
	fmt.Println(concat())
	fmt.Println(strEq())
	fmt.Println(index())
	fmt.Println(indexVar())
	fmt.Println(indexStr())
	fmt.Println(ptrField())
	af, an := addrField()
	fmt.Println(*af, an)
	fmt.Println(conv())
	fmt.Println(convInt())
	fmt.Println(toStr())
	fmt.Println(bytesStr())
	fmt.Println(toArr())
	fmt.Println(structLit())
	fmt.Println(pairLit())
	fmt.Println(arrLit())
	fmt.Println(sliceLit())
	pl, ln := ptrLit()
	fmt.Println(*pl, ln)
	nl, nn := nestLit()
	fmt.Println(*nl[0], nn)
	fl, fn := funcLit()
	fmt.Println(fl(), fn)
	fmt.Println(pairAny())
	fmt.Println(pairAnyConv())
	fmt.Println(pairEq())
	fmt.Println(intAny())
	fmt.Println(strAny())
	fmt.Println(oneAny())
	fmt.Println(anyAny())
	fmt.Println(three())
	fmt.Println(generic(3))
	fmt.Println(generic(Pair{1, 2}))
	fmt.Println(genericAny("s"))
	allPanics()
	fmt.Println(ifInit())
	fmt.Println(elseIfInit(true))
	fmt.Println(elseIfInit(false))
	fmt.Println(forInit())
	fmt.Println(switchInit())
	fmt.Println(typeSwitchInit())
	fmt.Println(initShadow())
	fmt.Println(labelGoto())
	fmt.Println(labelFor())
	fmt.Println(labelSwitch())
	fmt.Println(labelIf())
	fmt.Println(leftDeref())
	fmt.Println(leftIndex())
	fmt.Println(leftSlice())
	fmt.Println(leftMap())
	fmt.Println(leftField())
	fmt.Println(leftCallFirst())
	fmt.Println(leftBoth())
	fmt.Println(leftMapLit())
	fmt.Println(leftMapFast())
	fmt.Println(leftMapPtr())
	fmt.Println(leftMapSlow())
	fmt.Println(leftMapBigElem())
	fmt.Println(leftMapGen(key4{}, setKey4))
}
