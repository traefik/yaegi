package vm

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"
)

// maxNestSrc declares the two ways to nest runs that the tests of
// Options.MaxNest use. fmt calls the String method of R(n) in a nested run,
// n+1 times in all (R(n) down to R(0)), and Sprint returns "0". Defer(n)
// uses no native code: each level runs the next one as a deferred call,
// which is a nested run too, n in all, and it returns n.
const maxNestSrc = `import "fmt"

type R int

func (r R) String() string {
	if r == 0 {
		return "0"
	}
	return fmt.Sprint(r - 1)
}

func Nest(n int) string { return fmt.Sprint(R(n)) }

func Defer(n int) (res int) {
	if n == 0 {
		return 0
	}
	defer func() { res = Defer(n-1) + 1 }()
	return 0
}
`

// TestEvalMaxNest checks that Options.MaxNest bounds the nested runs of a
// Session (issue #1768): MaxNest N allows exactly N nested runs, through a
// String method that fmt calls again and again as through deferred calls
// alone, and 0 or less is DefaultMaxNest.
func TestEvalMaxNest(t *testing.T) {
	for _, c := range []struct {
		maxNest int
		input   string
		want    string // the result, "" for ErrStackOverflow
	}{
		{0, "Nest(100)", "0"},
		{-1, "Nest(100)", "0"},
		{0, "Defer(100)", "100"},
		{200, "Nest(100)", "0"},
		{50, "Nest(100)", ""},
		{50, "Nest(49)", "0"}, // 50 nested runs
		{50, "Nest(50)", ""},  // 51
		{1, "Nest(0)", "0"},
		{1, "Nest(1)", ""},
		{50, "Defer(50)", "50"},
		{50, "Defer(51)", ""},
		// A low value bounds plain Go code: no native callback here.
		{2, "Defer(2)", "2"},
		{2, "Defer(3)", ""},
	} {
		t.Run(fmt.Sprintf("%d/%s", c.maxNest, c.input), func(t *testing.T) {
			s, err := NewSession(Options{Unrestricted: true, MaxNest: c.maxNest})
			if err != nil {
				t.Fatal(err)
			}
			want := c.maxNest
			if want <= 0 {
				want = DefaultMaxNest
			}
			if s.m.MaxNest != want {
				t.Errorf("machine MaxNest %d, want %d", s.m.MaxNest, want)
			}
			evalValues(t, s, maxNestSrc)
			if c.want == "" {
				if _, err := s.Eval(context.Background(), c.input); !errors.Is(err, ErrStackOverflow) {
					t.Errorf("error %v, want %v", err, ErrStackOverflow)
				}
				return
			}
			if got := evalValues(t, s, c.input); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

// TestLoadMaxNest checks Options.MaxNest through Load, with the same exact
// bound as in a Session, and that a plugin of LoadCached has the MaxNest of
// its own Options, not the one of the plugin it is loaded from.
func TestLoadMaxNest(t *testing.T) {
	needSource(t)
	dir, pkg := writePlugin(t, "package p\n\n"+maxNestSrc)
	p, err := Load(Options{Dir: dir, MaxNest: 50}, pkg)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	q, err := p.LoadCached(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if p.M.MaxNest != 50 || q.M.MaxNest != DefaultMaxNest {
		t.Errorf("MaxNest %d and %d, want 50 and %d", p.M.MaxNest, q.M.MaxNest, DefaultMaxNest)
	}
	for _, c := range []struct {
		p     *Plugin
		fn    string
		n     int
		want  any
		fails bool
	}{
		{p, "Nest", 49, "0", false},
		{p, "Nest", 50, nil, true},
		{p, "Defer", 50, 50, false},
		{p, "Defer", 51, nil, true},
		{q, "Nest", 50, "0", false},
		{q, "Defer", 51, 51, false},
	} {
		res, err := c.p.Call(context.Background(), c.fn, c.n)
		if c.fails {
			if !errors.Is(err, ErrStackOverflow) {
				t.Errorf("MaxNest %d, %s(%d): error %v, want %v", c.p.M.MaxNest, c.fn, c.n, err, ErrStackOverflow)
			}
			continue
		}
		if err != nil {
			t.Errorf("MaxNest %d, %s(%d): %v", c.p.M.MaxNest, c.fn, c.n, err)
			continue
		}
		if got, err := res[0].Interface(); err != nil || got != c.want {
			t.Errorf("MaxNest %d, %s(%d): got %v (%v), want %v", c.p.M.MaxNest, c.fn, c.n, got, err, c.want)
		}
	}
}

// TestMaxNestLimit checks that Load, LoadCached and NewSession refuse a
// MaxNest above MaxNestLimit: that many nested runs could pass the largest
// Go stack, a fatal error that ends the host (100000 runs through a String
// method did). MaxNestLimit itself is accepted.
func TestMaxNestLimit(t *testing.T) {
	needSource(t)
	refused := func(what string, err error) {
		t.Helper()
		var le *LoadError
		if err == nil || !errors.As(err, &le) || !strings.Contains(err.Error(), "MaxNestLimit") {
			t.Errorf("%s: error %v, want a *LoadError about MaxNestLimit", what, err)
		}
	}
	dir, pkg := writePlugin(t, "package p\n\n"+maxNestSrc)
	for _, n := range []int{MaxNestLimit + 1, 100000, math.MaxInt} {
		_, err := NewSession(Options{Unrestricted: true, MaxNest: n})
		refused(fmt.Sprintf("NewSession with MaxNest %d", n), err)
		_, err = Load(Options{Dir: dir, MaxNest: n}, pkg)
		refused(fmt.Sprintf("Load with MaxNest %d", n), err)
	}
	p, err := Load(Options{Dir: dir, MaxNest: MaxNestLimit}, pkg)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if p.M.MaxNest != MaxNestLimit {
		t.Errorf("MaxNest %d, want %d", p.M.MaxNest, MaxNestLimit)
	}
	_, err = p.LoadCached(dir, Options{MaxNest: MaxNestLimit + 1})
	refused("LoadCached", err)
	if s, err := NewSession(Options{Unrestricted: true, MaxNest: MaxNestLimit}); err != nil || s.m.MaxNest != MaxNestLimit {
		t.Errorf("NewSession with MaxNestLimit: %v", err)
	}
}

// TestNestStackGuard checks that the nested runs also stop with
// ErrStackOverflow when the Go stack of the goroutine is almost full, before
// MaxNest runs: the count alone does not protect a machine whose MaxNest is
// set by hand, nor a host that lowered runtime/debug.SetMaxStack. The test
// lowers the guard to 8 MiB instead of filling a real stack, and keeps
// MaxNest at a count that is safe without the guard.
func TestNestStackGuard(t *testing.T) {
	if !stackGuardOK {
		t.Skip("no stack guard on this platform")
	}
	s, err := NewSession(Options{Unrestricted: true})
	if err != nil {
		t.Fatal(err)
	}
	evalValues(t, s, "import \"fmt\"\nvar runs int\ntype I int\nfunc (i I) String() string { runs++; return fmt.Sprint(i+1) }")
	defer setStackGuard()
	stackGuardMax.Store(8 << 20) // after NewSession, which sets it again
	_, err = s.Eval(context.Background(), "fmt.Sprint(I(0))")
	setStackGuard()
	if !errors.Is(err, ErrStackOverflow) {
		t.Fatalf("error %v, want %v", err, ErrStackOverflow)
	}
	// About 6 KB of stack per run (9 KB with -race): far fewer runs than
	// MaxNest fit in 8 MiB.
	runs, err := strconv.Atoi(evalValues(t, s, "runs"))
	if err != nil || runs < 100 || runs >= DefaultMaxNest/2 {
		t.Errorf("%d nested runs (%v) before the guard, want 100 to %d", runs, err, DefaultMaxNest/2)
	}
}

// TestNestUnwindLinear checks that the time to unwind a goroutine stopped
// with ErrStackOverflow grows as the number of nested runs. Each nested run
// asked for the first context of the goroutine by a walk of all the
// contexts below it (rootCtx): 20000 runs took 3.5 s where 5000 took 0.2 s,
// and neither Budget nor the context of the call bounds this time.
func TestNestUnwindLinear(t *testing.T) {
	if testing.Short() {
		t.Skip("timing")
	}
	unwind := func(maxNest int) time.Duration {
		best := time.Duration(math.MaxInt64)
		for range 3 {
			s, err := NewSession(Options{Unrestricted: true, MaxNest: maxNest})
			if err != nil {
				t.Fatal(err)
			}
			evalValues(t, s, maxNestSrc)
			start := time.Now()
			if _, err := s.Eval(context.Background(), "Nest(1000000)"); !errors.Is(err, ErrStackOverflow) {
				t.Fatalf("MaxNest %d: error %v, want %v", maxNest, err, ErrStackOverflow)
			}
			best = min(best, time.Since(start))
		}
		return best
	}
	small, large := unwind(MaxNestLimit/8), unwind(MaxNestLimit)
	// 8 times the runs: about 8 times the time, 64 times with the walk.
	if large > 25*small {
		t.Errorf("unwinding %d nested runs took %v, %d took %v: more than 25 times", MaxNestLimit, large, MaxNestLimit/8, small)
	}
}

// TestStackGuardMargin checks the part of the stack that the guard leaves
// free: 1/128 of a large stack, at least 64 KiB, and half of a small one.
func TestStackGuardMargin(t *testing.T) {
	for largest, want := range map[uintptr]uintptr{
		512 << 20: 4 << 20,
		8 << 20:   64 << 10,
		256 << 10: 64 << 10,
		64 << 10:  32 << 10,
	} {
		if got := stackGuardMargin(largest); got != want {
			t.Errorf("stackGuardMargin(%d) = %d, want %d", largest, got, want)
		}
	}
}
