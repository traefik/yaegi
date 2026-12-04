//go:build wasm

package vm

// wasm has no getg that gives the runtime structure (getg_other.go): the
// guard of stackguard.go is off.

// MaxNestLimit is the largest Options.MaxNest that a load accepts. On wasm
// the stack cost of a nested run is not measured and the stack guard is
// off (stackFull), so it is DefaultMaxNest, the limit of the 32-bit
// platforms.
const MaxNestLimit = DefaultMaxNest

func stackUsed() uintptr  { return 0 }
func stackBoundsOK() bool { return false }
