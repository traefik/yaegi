package main

import (
	"context"
	"fmt"
	"strings"
)

func main() {
	var s fmt.Stringer = new(strings.Builder)
	var ok bool
	s, ok = context.Background().Value("missing").(fmt.Stringer)
	fmt.Println(s == nil, ok)
	_, ok = context.Background().Value("missing").(fmt.Stringer)
	fmt.Println(ok)
}

// Output:
// true false
// false
