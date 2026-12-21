package main

import (
	"context"
	"fmt"
)

func main() {
	_ = context.Background().Value("missing").(fmt.Stringer)
}

// Error:
// interface conversion: interface {} is nil, not fmt.Stringer
