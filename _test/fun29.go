package main

import (
	"fmt"
	"strings"
)

type T struct{ n int }

func (t T) method(string) int {
	n := 1
	return n + t.n
}

func one(string) int {
	n := 1
	return n
}

func zero(int) int {
	var n int
	return n
}

func many(int, string, bool) (r int) {
	var a, b int
	r = a + b
	return
}

func variadic(...string) int {
	n := 1
	return n
}

func main() {
	fmt.Println(one("x"), zero(42), many(3, "x", true), variadic("x", "y"))
	fmt.Println(T{2}.method("x"))

	// Call the function from compiled code.
	fmt.Println(strings.Map(func(rune) rune {
		r := 'x'
		return r
	}, "abc"))
}

// Output:
// 1 0 0 1
// 3
// xxx
