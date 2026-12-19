package main

import "fmt"

type A struct{}

type I int

func match(x interface{}) string {
	switch x.(type) {
	case A:
		return "A"
	case *A:
		return "*A"
	case string:
		return "string"
	case int:
		return "int"
	default:
		return "default"
	}
}

func main() {
	var a interface{} = A{}
	switch a.(type) {
	case A:
		fmt.Println("A")
	default:
		fmt.Println("default")
	}

	var p interface{} = &A{}
	switch p.(type) {
	case A:
		fmt.Println("wrong A")
	case *A:
		fmt.Println("*A")
	default:
		fmt.Println("default")
	}

	switch a.(type) {
	case int, A:
		fmt.Println("multi")
	default:
		fmt.Println("default")
	}

	fmt.Println(match(A{}), match(&A{}), match("s"), match(1), match(1.5))
}

// Output:
// A
// *A
// multi
// A *A string int default
