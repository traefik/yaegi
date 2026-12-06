package main

import "fmt"

type R struct{ W, H int }

func (r R) Area() int       { return r.W * r.H }
func (r R) String() string { return fmt.Sprintf("%dx%d", r.W, r.H) }

type Shape interface{ Area() int }

func main() {
	rs := []R{{1, 2}, {3, 4}}
	var strs []fmt.Stringer
	for i := range rs {
		strs = append(strs, rs[i])
	}
	rs[0].W = 99
	fmt.Println(strs[0].String(), strs[1].String())

	r := R{2, 3}
	var s Shape = r
	var a any = r
	r.W = 100
	fmt.Println(s.Area(), a.(R).W, fmt.Sprint(a))

	var shapes []Shape
	var items []any
	cur := R{H: 1}
	for i := 1; i <= 3; i++ {
		cur.W = i
		shapes = append(shapes, cur)
		items = append(items, cur)
	}
	fmt.Println(shapes[0].Area(), shapes[1].Area(), shapes[2].Area(), items[0], items[1], items[2])
}

// Output:
// 1x2 3x4
// 6 2 2x3
// 1 2 3 1x1 2x1 3x1
