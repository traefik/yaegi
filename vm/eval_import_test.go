package vm

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// TestEvalNamedImports checks that a named import, and a path whose last
// element is not the package name, are accepted and do not make the next
// inputs fail (issue #1764).
func TestEvalNamedImports(t *testing.T) {
	s := evalSession(t, new(bytes.Buffer))
	steps := []struct{ src, want string }{
		{`import str "strings"`, ""},
		{"1 + 1", "2"},
		{`import mrand "math/rand"`, ""},
		{`import "math/rand/v2"`, ""},
		{`str.ToUpper("ok")`, "OK"},
		{"mrand.Intn(1) + rand.IntN(1)", "0"},
		{"import (\n\t\"fmt\"\n\ts \"strings\"\n)\nfunc up(v string) string { return s.ToUpper(v) }\nfmt.Sprint(up(\"a\"))", "A"},
	}
	for _, st := range steps {
		if got := evalValues(t, s, st.src); got != st.want {
			t.Errorf("Eval(%q) = %q, want %q", st.src, got, st.want)
		}
	}
}

// evalSteps runs the inputs of steps in s, and checks their values.
func evalSteps(t *testing.T, s *Session, steps []struct{ src, want string }) {
	t.Helper()
	for _, st := range steps {
		if got := evalValues(t, s, st.src); got != st.want {
			t.Errorf("Eval(%q) = %q, want %q", st.src, got, st.want)
		}
	}
}

// evalRefused checks that s refuses each input of errs with its error, and
// that the session still works after them.
func evalRefused(t *testing.T, s *Session, errs []struct{ src, want string }) {
	t.Helper()
	for _, e := range errs {
		_, err := s.Eval(context.Background(), e.src)
		if err == nil || !strings.Contains(err.Error(), e.want) {
			t.Errorf("Eval(%q): error %v, want %q", e.src, err, e.want)
		}
	}
	if got := evalValues(t, s, "var s string = \"x\"; len(s) + 1"); got != "2" {
		t.Errorf("after the errors: %q, want 2", got)
	}
}

// TestEvalImportKinds checks the dot and blank imports, and that a name
// that starts with an underscore is a name, not a blank import.
func TestEvalImportKinds(t *testing.T) {
	s := evalSession(t, new(bytes.Buffer))
	evalSteps(t, s, []struct{ src, want string }{
		{`import _strings "strings"`, ""},
		{`_strings.ToUpper("a")`, "A"},
		{`import _osx "os"`, ""},
		{"_osx.Getpid() > 0", "true"},
		{`import _ "embed"`, ""},
		{"import (\n\t_ \"os\"\n\t_ \"os\"\n\t_ \"strings\"\n)", ""},
		{`import . "strconv"`, ""},
		{"Itoa(12) + _strings.Repeat(\"a\", 2)", "12aa"},
		// A dot import of a later input does not replace the first one.
		{`import . "unicode/utf8"`, ""},
		{`Itoa(RuneLen('a'))`, "1"},
	})
}

// TestEvalImportRebind checks that a name is bound to the last import or
// declaration of the session, as for a function declared again; the code of
// earlier inputs keeps the package that it used.
func TestEvalImportRebind(t *testing.T) {
	s := evalSession(t, new(bytes.Buffer))
	evalSteps(t, s, []struct{ src, want string }{
		// An import after an import.
		{`import x "strings"`, ""},
		{`func up(v string) string { return x.ToUpper(v) }`, ""},
		{`import x "strconv"`, ""},
		{`x.Itoa(3) + up("a")`, "3A"},
		{`import "math/rand"`, ""},
		{`import "math/rand/v2"`, ""},
		{"rand.IntN(1)", "0"},
		// A declaration after an import.
		{"x := 1", ""},
		{"x + 1", "2"},
		{`import str "strings"`, ""},
		{"func str() int { return 3 }", ""},
		{"str()", "3"},
		{`import str "strings"`, ""},
		{"type str int", ""},
		{"str(4)", "4"},
		{`import str "strings"`, ""},
		{"var str = 5\nconst k = 1", ""},
		{"str + k", "6"},
		// An import after a declaration.
		{`import x "strconv"`, ""},
		{"x.Itoa(7)", "7"},
		{`import str "strings"; str.ToLower("A")`, "a"},
		{`up("b")`, "B"},
	})
}

// TestEvalImportLater checks that a function of a later input can be the
// only user of an import.
func TestEvalImportLater(t *testing.T) {
	s := evalSession(t, new(bytes.Buffer))
	evalSteps(t, s, []struct{ src, want string }{
		{`import str "strings"`, ""},
		{"n := 2", ""},
		{"func rep(v string) string { return str.Repeat(v, n) }", ""},
		{`rep("ab")`, "abab"},
	})
}

// TestEvalImportErrors checks the imports that Eval refuses, with the
// position of the input, and that the session still works after them: a
// refused import is not in the next inputs.
func TestEvalImportErrors(t *testing.T) {
	s := evalSession(t, new(bytes.Buffer))
	evalValues(t, s, `import "strings"`)
	evalRefused(t, s, []struct{ src, want string }{
		// A name that every later input would see in place of a
		// predeclared or generated one.
		{`import string "strings"`, "eval:1:8: import string \"strings\": string is a predeclared identifier"},
		{"import (\n\t\"fmt\"\n\tlen \"strings\"\n)", "eval:3:2: import len \"strings\": len is a predeclared identifier"},
		{`import int "strconv"`, "int is a predeclared identifier"},
		{`import error "errors"`, "error is a predeclared identifier"},
		{`import _eval_r0 "strings"`, "eval:1:8: import _eval_r0 \"strings\": the names that start with _eval_ are reserved"},
		{`import _eval_run "strings"`, "the names that start with _eval_ are reserved"},
		{`import init "strings"`, "eval:1:8: cannot import package as init"},
		// The block of len: the whole input is refused.
		{"fmt.Sprint(1)", "undefined: fmt"},
		// Two imports of one name in one input.
		{"import (\n\tx \"strings\"\n\tx \"strconv\"\n)", "eval:3:2: x redeclared in this block\neval:2:2: \tother declaration of x"},
		{"import rand \"strings\"\nimport \"math/rand\"", "eval:2:8: rand redeclared in this block\neval:1:8: \tother declaration of rand"},
		{`import "fmt"; import "fmt"`, "eval:1:22: fmt redeclared in this block"},
		{"x.Itoa(1)", "undefined: x"},
		// An import and a declaration of one name in one input.
		{"import str \"strings\"\nfunc str() {}", "eval:2:6: str already declared through import of package strings (\"strings\")\neval:1:8: \tother declaration of str"},
		{"import str \"strings\"\nstr := 1", "eval:2:1: str already declared through import of package strings (\"strings\")\neval:1:8: \tother declaration of str"},
		// The same after a declaration: the variable keeps its position.
		{"import str \"strings\"\nfunc f() {}\nstr := 1", "eval:3:1: str already declared through import of package strings (\"strings\")\neval:1:8: \tother declaration of str"},
		// A declaration that replaces an import, and uses it.
		{`strings := strings.ToUpper("a")`, "eval:1:12: strings is declared again in this input, which also uses the package strings"},
		{`a := strings.ToUpper("a"); strings := 2`, "eval:1:6: strings is declared again in this input"},
		{`func strings() string { return strings.ToUpper("a") }`, "eval:1:40: strings.ToUpper undefined"},
	})
	if got := evalValues(t, s, `strings.ToUpper("z")`); got != "Z" {
		t.Errorf("strings after the errors: %q, want Z", got)
	}
}

// TestEvalDotImportNames checks the limit of a dot import: its exported
// names stay declared for the session, so a declaration of one of them is
// refused, at its position, and a dot import is refused after a
// declaration of one of its names. The session works after each error.
func TestEvalDotImportNames(t *testing.T) {
	s := evalSession(t, new(bytes.Buffer))
	evalValues(t, s, `import . "strings"`)
	evalRefused(t, s, []struct{ src, want string }{
		{"Repeat := 3", "eval:1:1: Repeat already declared through dot-import of package strings"},
		{"x := 1\nToUpper := x", "eval:2:1: ToUpper already declared through dot-import of package strings"},
		{"var ToUpper = 1", "eval:1:5: ToUpper already declared through dot-import of package strings"},
		{"func Fields() {}", "eval:1:6: Fields already declared through dot-import of package strings"},
	})
	if got := evalValues(t, s, `Repeat("a", 2) + ToUpper("b")`); got != "aaB" {
		t.Errorf("the names of the dot import after the errors: %q, want aaB", got)
	}

	s = evalSession(t, new(bytes.Buffer))
	evalValues(t, s, "var Repeat = 3")
	evalRefused(t, s, []struct{ src, want string }{
		{`import . "strings"`, "Repeat already declared through dot-import of package strings"},
	})
	if got := evalValues(t, s, "Repeat + 1"); got != "4" {
		t.Errorf("Repeat after the refused dot import: %q, want 4", got)
	}
}

// TestEvalUnusedImportFilter checks that only the error of an unused
// import is dropped: another soft error of go/types can quote the source of
// the input. The error was dropped too, and the SSA build panicked.
func TestEvalUnusedImportFilter(t *testing.T) {
	s := evalSession(t, new(bytes.Buffer))
	evalValues(t, s, "type T struct{}\nfunc f(s string) T { return T{} }")
	evalRefused(t, s, []struct{ src, want string }{
		{`for range f("imported and not used") {}`, "eval:1:11: cannot range over f(\"imported and not used\")"},
		{`for range f("\"x\" imported as y and not used") {}`, "eval:1:11: cannot range over"},
	})
	for msg, want := range map[string]bool{
		`"strings" imported and not used`:                         true,
		`"math/rand/v2" imported as rand and not used`:            true,
		`"strings" imported as str and not used`:                  true,
		`cannot range over f("imported and not used")`:            false,
		`cannot range over f("\"x\" imported as y and not used")`: false,
		`declared and not used: x`:                                false,
	} {
		if got := isUnusedImport(msg); got != want {
			t.Errorf("isUnusedImport(%q) = %v, want %v", msg, got, want)
		}
	}
}
