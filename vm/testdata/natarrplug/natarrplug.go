// Package natarrplug reads array fields of the structs of natarr.
package natarrplug

import (
	"fmt"

	"github.com/traefik/yaegi/v2/vm/testdata/natarr"
)

// Report reads the array fields of natarr values in many shapes.
func Report() string {
	items := natarr.Items()
	owner := items[1].Owner
	s := fmt.Sprint(int(owner[0]), len(owner), items[0].Owner != items[1].Owner)
	m := map[natarr.ID]int{}
	for _, it := range items {
		m[it.Owner]++
	}
	p := &owner
	s += fmt.Sprint(" ", len(m), p[0], items[1].Tag[0], items[1].Nums, items[1].In.Key[0])
	for _, it := range items {
		s += fmt.Sprint(" ", it.Owner[0], it.Tag, it.Nums[2], it.In.Key[0])
	}
	it := items[0]
	s += fmt.Sprint(" ", it.Owner[0], natarr.Item1().Owner[0])
	a := natarr.Arr()
	s += fmt.Sprint(" ", a[1].Owner[0], a[0].Tag[0], a[1].Nums)
	bm := natarr.ByOwner()
	s += fmt.Sprint(" ", bm[1].Owner[0], bm[0].Nums[1])
	ps := natarr.PtrItems()
	s += fmt.Sprint(" ", ps[1].Owner[0], ps[0].Nums[0])
	s += fmt.Sprint(" ", owner.String(), natarr.First(owner), natarr.First(items[0].Owner))
	return s + " " + alias()
}

// alias writes a copy of a native array through a pointer into it.
func alias() string {
	items := natarr.Items()
	o := items[1].Owner
	q := &o[0]
	o = items[0].Owner
	o2 := o
	o[1] = 3
	o3 := o
	o3[2] = 4
	return fmt.Sprint(*q, o2[1], o[1], o[2], o3[2], o == o3, natarr.First(o))
}
