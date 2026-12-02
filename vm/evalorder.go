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
// The rewrite is done only when every value of the list (and every operand
// on the left of an assignment) is either a call or an expression that makes
// no call, no receive and no map read: then the order of the rewritten
// statement is the order of gc. Other lists are left as they are.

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
	o := &callOrder{pkg: tp, info: info}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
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
	pkg  *types.Package
	info *types.Info
	n    int
}

// list returns stmts with the statements that need it rewritten.
func (o *callOrder) list(stmts []ast.Stmt) []ast.Stmt {
	var out []ast.Stmt
	for i, s := range stmts {
		pre := o.stmt(s)
		if pre == nil {
			if out != nil {
				out = append(out, s)
			}
			continue
		}
		if out == nil {
			out = append(make([]ast.Stmt, 0, len(stmts)+len(pre)), stmts[:i]...)
		}
		out = append(out, pre...)
		out = append(out, s)
	}
	if out == nil {
		return stmts
	}
	return out
}

// stmt rewrites the values of s in place, when s needs it, and returns the
// declarations of the new variables, to put before s.
func (o *callOrder) stmt(s ast.Stmt) []ast.Stmt {
	switch s := s.(type) {
	case *ast.ReturnStmt:
		return o.values(s.Results, nil)
	case *ast.AssignStmt:
		if s.Tok != token.ASSIGN && s.Tok != token.DEFINE {
			return nil
		}
		if len(s.Lhs) != len(s.Rhs) {
			return nil
		}
		return o.values(s.Rhs, s.Lhs)
	case *ast.DeclStmt:
		g, ok := s.Decl.(*ast.GenDecl)
		if !ok || g.Tok != token.VAR {
			return nil
		}
		var pre []ast.Stmt
		for _, spec := range g.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok || len(vs.Names) != len(vs.Values) {
				continue
			}
			pre = append(pre, o.values(vs.Values, nil)...)
		}
		return pre
	}
	return nil
}

// values rewrites the calls of vals when a value before a call reads a
// variable, and returns the declarations of the new variables. lhs are the
// operands on the left of an assignment, if any.
func (o *callOrder) values(vals, lhs []ast.Expr) []ast.Stmt {
	if len(vals) < 2 {
		return nil
	}
	for _, e := range lhs {
		if !o.plainLHS(e) {
			return nil
		}
	}
	read, need := false, false
	for _, e := range vals {
		switch {
		case o.isCall(e):
			if read {
				need = true
			}
		case o.plain(e):
			if o.info.Types[e].Value == nil {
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
		t := o.info.TypeOf(e)
		if t == nil {
			return pre
		}
		if _, ok := t.(*types.Tuple); ok {
			return pre
		}
		pos := e.Pos()
		o.n++
		name := "ord·" + strconv.Itoa(o.n)
		v := types.NewVar(pos, o.pkg, name, t)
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

// plain reports whether e makes no call, no receive and no map read, so
// that gc evaluates it after the calls of the statement.
func (o *callOrder) plain(e ast.Expr) bool {
	if e == nil {
		return true
	}
	if tv, ok := o.info.Types[e]; ok && tv.Value != nil {
		return true
	}
	switch e := e.(type) {
	case *ast.Ident, *ast.BasicLit, *ast.FuncLit:
		return true
	case *ast.ParenExpr:
		return o.plain(e.X)
	case *ast.SelectorExpr:
		if sel, ok := o.info.Selections[e]; ok {
			// A method value binds its receiver: leave it.
			return sel.Kind() == types.FieldVal && o.plain(e.X)
		}
		return true // a qualified identifier
	case *ast.StarExpr:
		return o.plain(e.X)
	case *ast.UnaryExpr:
		return e.Op != token.ARROW && o.plain(e.X)
	case *ast.BinaryExpr:
		return o.plain(e.X) && o.plain(e.Y)
	case *ast.IndexExpr:
		if o.isMap(e.X) {
			return false
		}
		return o.plain(e.X) && o.plain(e.Index)
	case *ast.IndexListExpr:
		return true // a generic function with its type arguments
	case *ast.SliceExpr:
		return o.plain(e.X) && o.plain(e.Low) && o.plain(e.High) && o.plain(e.Max)
	case *ast.TypeAssertExpr:
		return o.plain(e.X)
	case *ast.KeyValueExpr:
		return o.plain(e.Key) && o.plain(e.Value)
	case *ast.CompositeLit:
		for _, x := range e.Elts {
			if !o.plain(x) {
				return false
			}
		}
		return true
	case *ast.CallExpr:
		if o.info.Types[e.Fun].IsType() {
			return len(e.Args) == 1 && o.plain(e.Args[0])
		}
		b := o.builtin(e.Fun)
		if b == nil {
			return false
		}
		switch b.Name() {
		case "copy", "recover", "clear", "delete", "close", "panic", "print", "println":
			return false
		}
		for _, a := range e.Args {
			if !o.plain(a) {
				return false
			}
		}
		return true
	}
	return false
}

// plainLHS reports whether e, on the left of an assignment, makes no call
// and no receive.
func (o *callOrder) plainLHS(e ast.Expr) bool {
	if x, ok := ast.Unparen(e).(*ast.IndexExpr); ok && o.isMap(x.X) {
		return o.plain(x.X) && o.plain(x.Index)
	}
	return o.plain(e)
}

func (o *callOrder) isMap(e ast.Expr) bool {
	t := o.info.TypeOf(e)
	if t == nil {
		return true
	}
	if _, ok := t.(*types.TypeParam); ok {
		return true // its core type may be a map: leave it
	}
	_, ok := t.Underlying().(*types.Map)
	return ok
}
