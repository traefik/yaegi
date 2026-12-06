package main

import (
	"errors"
	"fmt"
)

type ValidationError struct {
	Field string
	Line  int
}

func (e ValidationError) Error() string { return fmt.Sprintf("%s on line %d", e.Field, e.Line) }

func main() {
	// Each struct value converted to an interface is a copy.
	var errs []error
	for line, field := range []string{"name", "email", "age"} {
		errs = append(errs, ValidationError{Field: field, Line: line + 1})
	}
	fmt.Println(errors.Join(errs...))

	var cur ValidationError
	var errs2 []error
	for line, field := range []string{"id", "zip"} {
		cur.Field, cur.Line = field, line+10
		errs2 = append(errs2, cur)
	}
	fmt.Println(errs2[0], errs2[1])
}

// Output:
// name on line 1
// email on line 2
// age on line 3
// id on line 10 zip on line 11
