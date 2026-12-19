package main

import "fmt"

var trace []string

func v(name string, r bool) bool {
	trace = append(trace, name)
	return r
}

func main() {
	a, b := false, true
	switch {
	case a, b:
		fmt.Println("taken")
	default:
		fmt.Println("default")
	}

	switch {
	case v("a", false), v("b", false):
		fmt.Println("first", trace)
	case v("c", false), v("d", true), v("e", true):
		fmt.Println("second", trace)
	default:
		fmt.Println("default", trace)
	}

	switch {
	case a, b:
		fmt.Println("first clause")
	case b:
		fmt.Println("second clause")
	}
}

// Output:
// taken
// second [a b c d]
// first clause
