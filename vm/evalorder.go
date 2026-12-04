package vm

// The order of evaluation of a list of values (#1762).
//
// In a return statement or an assignment of several values, the Go spec does
// not say if a variable is read before or after a function call of the same
// list. In `return id, set(&id)` gc makes every call first, then reads the
// variables, so the caller gets the value that set stored. go/ssa reads id
// first. Published code depends on the order of gc (ulid.Parse of
// github.com/oklog/ulid/v2), so yaegi v2 follows it.
//
// Before the SSA build, orderCalls rewrites such a statement: each value that
// is a call is moved, in its order, to a new local variable declared just
// before the statement, and the statement reads that variable:
//
//	return id, set(&id)
//
// becomes
//
//	t := set(&id)
//	return id, t
//
// The same is done for the operands on the left of an assignment, that gc
// also reads after the calls:
//
//	arr[i], x = 1, set(&i)
//
// becomes
//
//	t := set(&i)
//	arr[i], x = 1, t
//
// The rewrite is done only when every value of the list is either a call or
// an expression that gc is known to evaluate after the calls of the list
// (plain), and every operand on the left makes no call: then the order of
// the rewritten statement is the order of gc. The rule of gc is not simple:
// it evaluates at their own place, before a later call, the operators && and
// ||, a slice expression, a type assertion, a map literal, a receive, a
// builtin (len, cap, append, min, real...), the conversion of a string to a
// slice, and a value that it must copy to convert it to an interface. A
// list with such a value, or with any form that was not compared with gc (a
// map read, a method value...), is left as it is.
//
// The statements that are rewritten: a return, an assignment or a var
// declaration in a list of statements or under a label, the specs of a var
// group (each spec keeps its place: a spec can use the variables of the
// specs before it), and the init statement of an if, for or switch (the new
// variables are declared before the statement, their names cannot be those
// of the program). Not rewritten: the post statement of a for, and the init
// statement of a labeled for or switch that is the target of a goto (the
// label must stay on the statement for break and continue, and the goto
// must make the calls again).
//
// gc also copies at once, to pass its address to the runtime, the operand
// of a conversion to an interface, of a comparison of structs or arrays, and
// the key of a map on the left, when it is not a variable in memory. A local
// variable is in memory when its address is taken; when it is not, gc can
// still read it after a call that assigns it (a function literal), or
// before when it inlines the literal. Such a list is left as it is too.
//
// The embedded sources of the standard library (stdtypes.Universe.Source)
// are not rewritten: all the loads of a process share their syntax, that
// the rewrite changes in place. They have no statement to rewrite today.

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"

	"golang.org/x/tools/go/packages"
)

// orderCalls rewrites the statements of files as said above. info must be
// the type information of files, for the package tp; it gets the objects of
// the new variables.
func orderCalls(tp *types.Package, files []*ast.File, info *types.Info) {
	if info == nil || info.Defs == nil || info.Uses == nil || info.Types == nil {
		return
	}
	o := &callOrder{pkg: tp, files: files, info: info}
	for _, f := range files {
		o.stack = o.stack[:0]
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				o.stack = o.stack[:len(o.stack)-1]
				return true
			}
			o.stack = append(o.stack, n)
			switch n := n.(type) {
			case *ast.BlockStmt:
				n.List = o.list(n.List)
			case *ast.CaseClause:
				n.Body = o.list(n.Body)
			case *ast.CommClause:
				n.Body = o.list(n.Body)
			}
			return true
		})
	}
}

// orderCallsPkgs is orderCalls for pkgs and their dependencies that have
// their syntax (the go list loader).
func orderCallsPkgs(pkgs []*packages.Package) {
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		if p.Types != nil && len(p.Syntax) > 0 {
			orderCalls(p.Types, p.Syntax, p.TypesInfo)
		}
	})
}

type callOrder struct {
	pkg   *types.Package
	files []*ast.File
	info  *types.Info
	n     int
	stack []ast.Node            // the nodes around the list of statements
	gotos map[types.Object]bool // the labels that a goto names (gotoTarget)
	addrs map[types.Object]bool // the variables whose address is taken (inMemory)
}

// list returns stmts with the statements that need it rewritten.
func (o *callOrder) list(stmts []ast.Stmt) []ast.Stmt {
	var out []ast.Stmt
	for i, s := range stmts {
		repl := o.stmt(s)
		if repl == nil {
			if out != nil {
				out = append(out, s)
			}
			continue
		}
		if out == nil {
			out = append(make([]ast.Stmt, 0, len(stmts)+len(repl)), stmts[:i]...)
		}
		out = append(out, repl...)
	}
	if out == nil {
		return stmts
	}
	return out
}

// stmt rewrites s, when s needs it, and returns the statements that replace
// it: the declarations of the new variables, then s. It returns nil when s
// is left as it is.
func (o *callOrder) stmt(s ast.Stmt) []ast.Stmt {
	switch s := s.(type) {
	case *ast.ReturnStmt:
		res := o.results()
		if res == nil || res.Len() != len(s.Results) {
			return nil
		}
		dst := make([]types.Type, res.Len())
		for i := range dst {
			dst[i] = res.At(i).Type()
		}
		return o.with(o.values(s.Results, nil, dst), s)
	case *ast.AssignStmt:
		if s.Tok != token.ASSIGN && s.Tok != token.DEFINE {
			return nil
		}
		if len(s.Lhs) != len(s.Rhs) {
			return nil
		}
		return o.with(o.values(s.Rhs, s.Lhs, o.typesOf(s.Lhs)), s)
	case *ast.DeclStmt:
		g, ok := s.Decl.(*ast.GenDecl)
		if !ok || g.Tok != token.VAR {
			return nil
		}
		// One declaration for each spec: the calls of a spec are made
		// after the specs before it, which can declare their operands.
		var out []ast.Stmt
		done := false
		for _, spec := range g.Specs {
			if vs, ok := spec.(*ast.ValueSpec); ok && len(vs.Names) == len(vs.Values) {
				names := make([]ast.Expr, len(vs.Names))
				for i, id := range vs.Names {
					names[i] = id
				}
				if pre := o.values(vs.Values, nil, o.typesOf(names)); pre != nil {
					out = append(out, pre...)
					done = true
				}
			}
			if len(g.Specs) == 1 {
				out = append(out, s)
				break
			}
			out = append(out, &ast.DeclStmt{Decl: &ast.GenDecl{TokPos: spec.Pos(), Tok: token.VAR, Specs: []ast.Spec{spec}}})
		}
		if !done {
			return nil
		}
		return out
	case *ast.LabeledStmt:
		switch s.Stmt.(type) {
		case *ast.ForStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt:
			// The label stays on the statement, for break and continue.
			// A goto to it would not make the calls again: leave it.
			if o.gotoTarget(s.Label) {
				return nil
			}
			repl := o.stmt(s.Stmt)
			if repl == nil {
				return nil
			}
			repl[len(repl)-1] = s
			return repl
		}
		// The label goes to the first new statement: a goto makes the
		// calls again.
		repl := o.stmt(s.Stmt)
		if repl == nil {
			return nil
		}
		s.Stmt = repl[0]
		repl[0] = s
		return repl
	case *ast.IfStmt:
		if e, ok := s.Else.(*ast.IfStmt); ok {
			// The calls of the init statement of an else if are made in
			// the else branch only.
			if repl := o.stmt(e); repl != nil {
				s.Else = &ast.BlockStmt{Lbrace: e.Pos(), List: repl, Rbrace: e.End()}
			}
		}
		return o.with(o.init(s.Init), s)
	case *ast.ForStmt:
		return o.with(o.init(s.Init), s)
	case *ast.SwitchStmt:
		return o.with(o.init(s.Init), s)
	case *ast.TypeSwitchStmt:
		return o.with(o.init(s.Init), s)
	}
	return nil
}

// with returns pre followed by s, or nil when pre is empty.
func (o *callOrder) with(pre []ast.Stmt, s ast.Stmt) []ast.Stmt {
	if pre == nil {
		return nil
	}
	return append(pre, s)
}

// init rewrites s, the init statement of an if, for or switch, and returns
// the declarations of the new variables, to put before the statement that
// has s. The names of the new variables are not names of the program, so
// they can be declared out of the scope of the statement.
func (o *callOrder) init(s ast.Stmt) []ast.Stmt {
	a, ok := s.(*ast.AssignStmt)
	if !ok {
		return nil
	}
	repl := o.stmt(a)
	if repl == nil {
		return nil
	}
	return repl[:len(repl)-1]
}

// results returns the results of the function that has the list of
// statements, or nil.
func (o *callOrder) results() *types.Tuple {
	for i := len(o.stack) - 1; i >= 0; i-- {
		var t types.Type
		switch n := o.stack[i].(type) {
		case *ast.FuncLit:
			t = o.info.TypeOf(n)
		case *ast.FuncDecl:
			if obj := o.info.Defs[n.Name]; obj != nil {
				t = obj.Type()
			}
		default:
			continue
		}
		if sig, ok := t.(*types.Signature); ok {
			return sig.Results()
		}
		return nil
	}
	return nil
}

// gotoTarget reports whether a goto names the label l.
func (o *callOrder) gotoTarget(l *ast.Ident) bool {
	if o.gotos == nil {
		o.gotos = map[types.Object]bool{}
		for _, f := range o.files {
			ast.Inspect(f, func(n ast.Node) bool {
				if b, ok := n.(*ast.BranchStmt); ok && b.Tok == token.GOTO && b.Label != nil {
					o.gotos[o.info.Uses[b.Label]] = true
				}
				return true
			})
		}
	}
	obj := o.info.Defs[l]
	return obj == nil || o.gotos[obj]
}

func (o *callOrder) typesOf(l []ast.Expr) []types.Type {
	ts := make([]types.Type, len(l))
	for i, e := range l {
		ts[i] = o.info.TypeOf(e)
	}
	return ts
}

// values rewrites the calls of vals when gc reads a variable after a call
// that go/ssa makes after the read: a value before the call, or an operand
// on the left. It returns the declarations of the new variables. lhs are
// the operands on the left of an assignment, if any, and dst the types that
// the values are assigned to.
func (o *callOrder) values(vals, lhs []ast.Expr, dst []types.Type) []ast.Stmt {
	if len(vals) < 2 {
		return nil
	}
	read := false
	for _, e := range lhs {
		if !o.plainLHS(e) {
			return nil
		}
		if _, ok := ast.Unparen(e).(*ast.Ident); !ok {
			read = true // go/ssa reads its operands before the calls
		}
	}
	need := false
	for i, e := range vals {
		switch {
		case o.isCall(e):
			t := o.info.TypeOf(e)
			if t == nil {
				return nil
			}
			if _, ok := t.(*types.Tuple); ok {
				return nil
			}
			if read {
				need = true
			}
		case o.plain(e, dst[i]):
			if tv := o.info.Types[e]; tv.Value == nil && !tv.IsNil() {
				read = true
			}
		default:
			return nil
		}
	}
	if !need {
		return nil
	}
	var pre []ast.Stmt
	for i, e := range vals {
		if !o.isCall(e) {
			continue
		}
		pos := e.Pos()
		o.n++
		name := "ord·" + strconv.Itoa(o.n)
		v := types.NewVar(pos, o.pkg, name, o.info.TypeOf(e))
		def := &ast.Ident{NamePos: pos, Name: name}
		use := &ast.Ident{NamePos: pos, Name: name}
		o.info.Defs[def] = v
		o.info.Uses[use] = v
		pre = append(pre, &ast.AssignStmt{Lhs: []ast.Expr{def}, TokPos: pos, Tok: token.DEFINE, Rhs: []ast.Expr{e}})
		vals[i] = use
	}
	return pre
}

// isCall reports whether e is a call of a function: not a conversion and not
// a builtin.
func (o *callOrder) isCall(e ast.Expr) bool {
	c, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	if o.info.Types[c.Fun].IsType() {
		return false
	}
	return o.builtin(c.Fun) == nil
}

// builtin returns the builtin that f names, or nil.
func (o *callOrder) builtin(f ast.Expr) *types.Builtin {
	switch f := ast.Unparen(f).(type) {
	case *ast.Ident:
		b, _ := o.info.Uses[f].(*types.Builtin)
		return b
	case *ast.SelectorExpr:
		b, _ := o.info.Uses[f.Sel].(*types.Builtin) // unsafe.Add, unsafe.Slice
		return b
	}
	return nil
}

// plain reports whether e, a value that is converted to the type dst (nil:
// no conversion), is one of the forms that gc evaluates after the calls of
// the statement. Each form was compared with gc; any other form is not
// plain.
func (o *callOrder) plain(e ast.Expr, dst types.Type) bool {
	if tv, ok := o.info.Types[e]; ok && (tv.Value != nil || tv.IsNil()) {
		return true
	}
	if !o.ifaceOK(e, dst) {
		return false
	}
	switch e := e.(type) {
	case *ast.Ident, *ast.FuncLit:
		return true
	case *ast.ParenExpr:
		return o.plain(e.X, nil)
	case *ast.SelectorExpr:
		if sel, ok := o.info.Selections[e]; ok {
			// A method value binds its receiver: leave it.
			return sel.Kind() == types.FieldVal && o.plain(e.X, nil)
		}
		return true // a qualified identifier
	case *ast.StarExpr:
		return o.plain(e.X, nil)
	case *ast.UnaryExpr:
		switch e.Op {
		case token.ADD, token.SUB, token.XOR, token.NOT, token.AND:
			return o.plain(e.X, nil)
		}
	case *ast.BinaryExpr:
		switch e.Op {
		case token.LAND, token.LOR:
			return false
		case token.EQL, token.NEQ:
			// An operand can be converted to the interface type of the
			// other one, and gc takes the address of structs and arrays.
			tx, ty := o.info.TypeOf(e.X), o.info.TypeOf(e.Y)
			return o.byAddrOK(e.X, ty) && o.byAddrOK(e.Y, tx) &&
				o.plain(e.X, ty) && o.plain(e.Y, tx)
		}
		return o.plain(e.X, nil) && o.plain(e.Y, nil)
	case *ast.IndexExpr:
		if o.info.Types[e.Index].IsType() {
			return true // a generic function with its type argument
		}
		if o.isMap(e.X) {
			return false
		}
		return o.plain(e.X, nil) && o.plain(e.Index, nil)
	case *ast.IndexListExpr:
		return true // a generic function with its type arguments
	case *ast.CompositeLit:
		return o.plainLit(e)
	case *ast.CallExpr:
		if len(e.Args) != 1 || !o.info.Types[e.Fun].IsType() {
			return false // a call, or a builtin
		}
		to, from := o.info.TypeOf(e.Fun), o.info.TypeOf(e.Args[0])
		if to == nil || from == nil {
			return false
		}
		// gc makes at once the slice of a string: []byte(s), []rune(s).
		if _, ok := to.Underlying().(*types.Slice); ok || isTypeParam(to) {
			if b, ok := from.Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 || isTypeParam(from) {
				return false
			}
		}
		return o.plain(e.Args[0], to)
	}
	return false
}

// plainLit is plain for a struct, array or slice literal. gc builds a map
// literal at once.
func (o *callOrder) plainLit(e *ast.CompositeLit) bool {
	t := o.info.TypeOf(e)
	if t == nil {
		return false
	}
	if p, ok := t.Underlying().(*types.Pointer); ok && e.Type == nil {
		t = p.Elem() // {...} for &T{...} in a literal of pointers
	}
	var elem types.Type
	switch u := t.Underlying().(type) {
	case *types.Struct:
		for i, x := range e.Elts {
			var ft types.Type
			if kv, ok := x.(*ast.KeyValueExpr); ok {
				id, _ := kv.Key.(*ast.Ident)
				f, _ := o.info.Uses[id].(*types.Var)
				if id == nil || f == nil {
					return false
				}
				ft, x = f.Type(), kv.Value
			} else if i < u.NumFields() {
				ft = u.Field(i).Type()
			} else {
				return false
			}
			if !o.plain(x, ft) {
				return false
			}
		}
		return true
	case *types.Array:
		elem = u.Elem()
	case *types.Slice:
		elem = u.Elem()
	default:
		return false
	}
	for _, x := range e.Elts {
		if kv, ok := x.(*ast.KeyValueExpr); ok {
			x = kv.Value // the key is a constant
		}
		if !o.plain(x, elem) {
			return false
		}
	}
	return true
}

// ifaceOK reports whether gc reads e after the calls when it converts it to
// the type dst. For a conversion to an interface, gc takes the address of
// the value, and copies it at once when it is not in memory, but for a
// value of one word (16, 32 or 64 bits with no pointer), a string and a
// slice.
func (o *callOrder) ifaceOK(e ast.Expr, dst types.Type) bool {
	if dst == nil || !isInterface(dst) {
		return true
	}
	t := o.info.TypeOf(e)
	if t == nil {
		return false
	}
	return isInterface(t) || byValue(t) || o.static(e) || o.inMemory(e)
}

// byAddrOK reports whether gc reads e, an operand of == or != whose other
// operand has the type other, after the calls: it takes the address of a
// struct or an array, as in ifaceOK. When e is converted to the interface
// type of the other operand, ifaceOK decides.
func (o *callOrder) byAddrOK(e ast.Expr, other types.Type) bool {
	t := o.info.TypeOf(e)
	if t == nil {
		return false
	}
	switch t.Underlying().(type) {
	case *types.Struct, *types.Array:
		if other != nil && isInterface(other) {
			return true
		}
	default:
		if !isTypeParam(t) {
			return true
		}
	}
	return o.static(e) || o.inMemory(e)
}

// static reports whether e reads no variable: a constant, nil, or a
// literal of them.
func (o *callOrder) static(e ast.Expr) bool {
	if tv, ok := o.info.Types[e]; ok && (tv.Value != nil || tv.IsNil()) {
		return true
	}
	switch e := e.(type) {
	case *ast.ParenExpr:
		return o.static(e.X)
	case *ast.KeyValueExpr:
		return o.static(e.Value)
	case *ast.CompositeLit:
		t := o.info.TypeOf(e)
		if t == nil {
			return false
		}
		switch t.Underlying().(type) {
		case *types.Struct, *types.Array:
			for _, x := range e.Elts {
				if !o.static(x) {
					return false
				}
			}
			return true
		}
	}
	return false
}

// inMemory reports whether e is a variable that gc reads in its memory, or
// a field or an element of one: a package variable, a local variable whose
// address is taken with &, or what a pointer or a slice gives.
func (o *callOrder) inMemory(e ast.Expr) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		v, ok := o.info.Uses[e].(*types.Var)
		if !ok {
			return false
		}
		if v.Pkg() != nil && v.Parent() == v.Pkg().Scope() {
			return true
		}
		if o.addrs == nil {
			o.addrs = map[types.Object]bool{}
			for _, f := range o.files {
				ast.Inspect(f, func(n ast.Node) bool {
					if u, ok := n.(*ast.UnaryExpr); ok && u.Op == token.AND {
						if id := o.root(u.X); id != nil {
							o.addrs[o.info.Uses[id]] = true
						}
					}
					return true
				})
			}
		}
		return o.addrs[v]
	case *ast.SelectorExpr:
		sel, ok := o.info.Selections[e]
		if !ok {
			_, ok := o.info.Uses[e.Sel].(*types.Var) // a qualified identifier
			return ok
		}
		return sel.Kind() == types.FieldVal && (sel.Indirect() || o.inMemory(e.X))
	case *ast.IndexExpr:
		if t := o.info.TypeOf(e.X); t != nil {
			switch t.Underlying().(type) {
			case *types.Slice, *types.Pointer:
				return true
			case *types.Array:
				return o.inMemory(e.X)
			}
		}
	case *ast.StarExpr:
		return true
	}
	return false
}

// root returns the variable that has e, the operand of &: x for x, x.f and
// x[i] of an array, or nil.
func (o *callOrder) root(e ast.Expr) *ast.Ident {
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			return x
		case *ast.SelectorExpr:
			if sel, ok := o.info.Selections[x]; !ok || sel.Kind() != types.FieldVal || sel.Indirect() {
				return nil
			}
			e = x.X
		case *ast.IndexExpr:
			t := o.info.TypeOf(x.X)
			if t == nil {
				return nil
			}
			if _, ok := t.Underlying().(*types.Array); !ok {
				return nil
			}
			e = x.X
		default:
			return nil
		}
	}
}

// byValue reports whether gc converts a value of type t to an interface
// without its address (dataWordFuncName of cmd/compile): a value with no
// pointer of 2, 4 or 8 bytes that is aligned as an integer of its size, or
// a struct or an array with a string or a slice as its only component. The
// sizes are the ones of the platform: a struct of two int is 8 bytes on a
// 32-bit platform, where an uint64 is aligned on 4 bytes.
func byValue(t types.Type) bool {
	if pointerFree(t) {
		size, align := gcSizes.Sizeof(t), gcSizes.Alignof(t)
		switch size {
		case 2, 4:
			if align == size {
				return true
			}
		case 8:
			if align == gcSizes.Alignof(types.Typ[types.Uint64]) {
				return true
			}
		}
	}
	for {
		switch u := t.Underlying().(type) {
		case *types.Struct:
			if u.NumFields() != 1 {
				return false
			}
			t = u.Field(0).Type()
		case *types.Array:
			if u.Len() != 1 {
				return false
			}
			t = u.Elem()
		case *types.Slice:
			return true
		case *types.Basic:
			return u.Kind() == types.String
		default:
			return false
		}
	}
}

// pointerFree reports whether a value of type t is made of booleans and
// numbers only.
func pointerFree(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return u.Info()&(types.IsBoolean|types.IsNumeric) != 0 && u.Info()&types.IsUntyped == 0
	case *types.Struct:
		for i := range u.NumFields() {
			if !pointerFree(u.Field(i).Type()) {
				return false
			}
		}
		return true
	case *types.Array:
		return pointerFree(u.Elem())
	}
	return false
}

// plainLHS reports whether e, on the left of an assignment, makes no call
// and no receive, and gc reads its operands after the calls. For the key
// of a map, it depends on the runtime function that gc calls (mapfast and
// mapKeyTemp of cmd/compile): see keyClass.
func (o *callOrder) plainLHS(e ast.Expr) bool {
	x, ok := ast.Unparen(e).(*ast.IndexExpr)
	if !ok || !o.isMap(x.X) {
		return o.plain(e, nil)
	}
	t, kt := o.info.TypeOf(x.X), o.info.TypeOf(x.Index)
	if t == nil || kt == nil {
		return false
	}
	m, ok := t.Underlying().(*types.Map)
	if !ok {
		return false
	}
	switch keyClass(m) {
	case keyDirect:
	case keyAddr:
		if !o.static(x.Index) && !(o.inMemory(x.Index) && types.Identical(kt, m.Key())) {
			return false
		}
	default:
		if !o.static(x.Index) {
			return false
		}
	}
	return o.plain(x.X, nil) && o.plain(x.Index, m.Key())
}

// How gc passes the key of a map to the runtime in an assignment.
const (
	// keyCopy: gc copies the key at once (a struct or an array that a fast
	// function gets as an integer or a string), or the class is not known
	// (a type parameter).
	keyCopy = iota
	// keyDirect: a fast function gets the key by value, gc reads it after
	// the calls.
	keyDirect
	// keyAddr: the runtime gets the address of the key, gc copies the key
	// at once when it is not a variable in memory.
	keyAddr
)

// mapMaxElemBytes is abi.MapMaxElemBytes: with a larger element, gc uses
// no fast function.
const mapMaxElemBytes = 128

// keyClass returns how gc passes a key of the map type m. The fast
// functions are for the keys compared as 4 or 8 bytes of memory and for
// strings.
func keyClass(m *types.Map) int {
	key, elem := m.Key(), m.Elem()
	if hasTypeParam(key) || hasTypeParam(elem) {
		return keyCopy
	}
	if gcSizes.Sizeof(elem) > mapMaxElemBytes {
		return keyAddr
	}
	switch keyAlg(key) {
	case algString:
		if isBasic(key, types.IsString) {
			return keyDirect
		}
		return keyCopy
	case algMem:
		size := gcSizes.Sizeof(key)
		if size != 4 && size != 8 {
			return keyAddr
		}
		if pointerFree(key) {
			if isBasic(key, types.IsInteger) {
				return keyDirect
			}
			return keyCopy
		}
		if size != gcSizes.Sizeof(types.Typ[types.Uintptr]) {
			return keyAddr // two words with a pointer
		}
		if onePointer(key) {
			return keyDirect
		}
		return keyCopy
	}
	return keyAddr
}

// The ways gc compares two values of a type, as far as keyClass needs them.
const (
	algOther  = iota // floats, interfaces, padded structs...
	algMem           // as memory
	algString        // as a string
)

// keyAlg is AlgType of cmd/compile for the type of a key.
func keyAlg(t types.Type) int {
	switch u := t.Underlying().(type) {
	case *types.Basic:
		switch {
		case u.Info()&types.IsString != 0:
			return algString
		case u.Info()&(types.IsBoolean|types.IsInteger) != 0, u.Kind() == types.UnsafePointer:
			return algMem
		}
	case *types.Pointer, *types.Chan:
		return algMem
	case *types.Array:
		switch a := keyAlg(u.Elem()); {
		case u.Len() == 1:
			return a
		case u.Len() == 0 || a == algMem:
			return algMem
		}
	case *types.Struct:
		n := u.NumFields()
		if n == 1 && u.Field(0).Name() != "_" {
			return keyAlg(u.Field(0).Type())
		}
		fields := make([]*types.Var, n)
		for i := range n {
			fields[i] = u.Field(i)
		}
		offs := gcSizes.Offsetsof(fields)
		for i, f := range fields {
			end := gcSizes.Sizeof(t)
			if i+1 < n {
				end = offs[i+1]
			}
			if f.Name() == "_" || keyAlg(f.Type()) != algMem || offs[i]+gcSizes.Sizeof(f.Type()) != end {
				return algOther
			}
		}
		return algMem
	}
	return algOther
}

// onePointer reports whether gc takes a value of type t as a pointer
// (IsPtrShaped of cmd/compile, for the types that a key can have).
func onePointer(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return u.Kind() == types.UnsafePointer
	case *types.Pointer, *types.Chan:
		return true
	}
	return false
}

func isBasic(t types.Type, info types.BasicInfo) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&info != 0
}

// hasTypeParam reports whether the size or the comparison of t depends on
// a type parameter.
func hasTypeParam(t types.Type) bool {
	if isTypeParam(t) {
		return true
	}
	switch u := t.Underlying().(type) {
	case *types.Array:
		return hasTypeParam(u.Elem())
	case *types.Struct:
		for i := range u.NumFields() {
			if hasTypeParam(u.Field(i).Type()) {
				return true
			}
		}
	}
	return false
}

func (o *callOrder) isMap(e ast.Expr) bool {
	t := o.info.TypeOf(e)
	if t == nil {
		return true
	}
	if isTypeParam(t) {
		return true // its core type may be a map: leave it
	}
	_, ok := t.Underlying().(*types.Map)
	return ok
}

func isTypeParam(t types.Type) bool {
	_, ok := types.Unalias(t).(*types.TypeParam)
	return ok
}

// isInterface reports whether t is an interface type, and not a type
// parameter.
func isInterface(t types.Type) bool {
	return !isTypeParam(t) && types.IsInterface(t)
}
