package vm

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// TestEvalMainPackage checks that the types of the inputs are in package
// main, as with go run (issue #1765).
func TestEvalMainPackage(t *testing.T) {
	s := evalSession(t, new(bytes.Buffer))
	evalValues(t, s, "import (\n\t\"fmt\"\n\t\"reflect\"\n\t\"runtime\"\n)\n\ntype Pod struct{ N int }\n\nfunc main() {}")
	got := evalValues(t, s, `fmt.Sprintf("%T %T %#v %v", Pod{}, &Pod{}, Pod{1}, reflect.TypeOf(Pod{}).PkgPath())`)
	if want := "main.Pod *main.Pod main.Pod{N:1} main"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	_, err := s.Eval(context.Background(), "var x any = Pod{}; _ = x.(fmt.Stringer)")
	if want := "interface conversion: main.Pod is not fmt.Stringer"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error %v, want %q", err, want)
	}
	evalValues(t, s, "func name() string { pc, _, _, _ := runtime.Caller(0); return runtime.FuncForPC(pc).Name() }")
	if got := evalValues(t, s, "name()"); got != "main.name" {
		t.Errorf("name() = %q, want main.name", got)
	}
	// The type checker names a type of an earlier input as the program does.
	_, err = s.Eval(context.Background(), "var n int = Pod{}")
	if want := "main.Pod"; err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), evalCheckName) {
		t.Errorf("error %v, want %q", err, want)
	}
}

// TestEvalMainDecl checks that an input may declare any main: the rules of
// go/types for the main of a package main do not apply to a Session.
func TestEvalMainDecl(t *testing.T) {
	tests := []struct {
		name   string
		inputs []string
		want   string // the values of the last input
	}{
		{"var", []string{"var main = 3", "main + 1"}, "4"},
		{"type", []string{"type main struct{ A int }", "main{1}"}, "{1}"},
		{"const", []string{"const main = 4", "main"}, "4"},
		{"func with arguments", []string{"func main(x int) int { return x + 1 }", "main(2)"}, "3"},
		{"generic func", []string{"func main[T any](x T) T { return x }", "main(2)"}, "2"},
		{"var and its use", []string{"var main int\nfunc f() int { return main }", "f()"}, "0"},
		{"short declaration", []string{"main := 3; main + 1"}, "4"},
		{"var after a short declaration", []string{"main := 3", "var main = 5", "main"}, "5"},
		{"short declaration after a func", []string{"func main() {}", "main := 3; main + 1"}, "4"},
		{"type of a later input", []string{"type main int", `import "fmt"`, `fmt.Sprintf("%T", main(1))`}, "main.main"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			s := evalSession(t, new(bytes.Buffer))
			var got string
			for _, src := range test.inputs {
				got = evalValues(t, s, src)
			}
			if got != test.want {
				t.Errorf("%q = %q, want %q", test.inputs[len(test.inputs)-1], got, test.want)
			}
		})
	}
	// A program: the clause package main and a func main that an input calls.
	var out bytes.Buffer
	s := evalSession(t, &out)
	evalValues(t, s, "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(\"hi\") }")
	evalValues(t, s, "main()")
	if got := out.String(); got != "hi\n" {
		t.Errorf("main() printed %q, want %q", got, "hi\n")
	}
}
