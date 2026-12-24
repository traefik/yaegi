package main

import "fmt"

type Stringer interface{ String() string }

type T struct{}

func (T) String() string { return "T" }

type S struct{ v string }

func main() {
	var w interface{} = 4
	t := "old"
	t, _ = w.(string)
	fmt.Println(t == "")

	for _, v := range []interface{}{"x", 1} {
		s, ok := v.(string)
		fmt.Println(v, s == "", ok)
	}

	m := map[string]string{"a": "A"}
	u := "old"
	u, _ = m["missing"]
	fmt.Println(u == "")
	u, ok := m["a"]
	fmt.Println(u, ok)
	k := "missing"
	u, ok = m[k]
	fmt.Println(u == "", ok)

	var n interface{}
	s2 := "old"
	s2, ok = n.(string)
	fmt.Println(s2 == "", ok)

	p := "old"
	pp := &p
	*pp, _ = w.(string)
	fmt.Println(*pp == "")

	st := S{"old"}
	st.v, _ = w.(string)
	fmt.Println(st.v == "")

	sl := []string{"old"}
	sl[0], _ = w.(string)
	fmt.Println(sl[0] == "")

	var str Stringer = T{}
	str, ok = w.(Stringer)
	fmt.Println(str == nil, ok)

	mi := map[string]interface{}{}
	iv := interface{}("old")
	iv, _ = mi["nope"]
	fmt.Println(iv == nil)

	_, _ = w.(string)
	_, _ = m["q"]
	fmt.Println("done")
}

// Output:
// true
// x false true
// 1 true false
// true
// A true
// true false
// true false
// true
// true
// true
// true false
// true
// done
