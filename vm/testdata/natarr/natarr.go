// Package natarr is a package of the host with array fields in structs:
// the tests of natarr_test.go register it with RegisterNativePackage and
// the plugin natarrplug uses it in ModeNative.
package natarr

import "fmt"

// ID is a byte array, as uuid.UUID.
type ID [16]byte

// String gives the first two bytes.
func (id ID) String() string { return fmt.Sprintf("id%d.%d", id[0], id[1]) }

// First gives the first byte.
func First(id ID) byte { return id[0] }

// Small is a small byte array.
type Small [4]byte

// Item holds arrays as fields.
type Item struct {
	Owner ID
	Tag   Small
	Nums  [3]int
	In    Inner
}

// Inner is a nested struct with an array field.
type Inner struct{ Key ID }

// Items gives a slice of structs with array fields.
func Items() []Item {
	return []Item{
		{Owner: ID{1}, Tag: Small{5}, Nums: [3]int{1, 2, 3}, In: Inner{ID{9}}},
		{Owner: ID{2}, Tag: Small{6}, Nums: [3]int{4, 5, 6}, In: Inner{ID{8}}},
	}
}

// Item1 gives one struct.
func Item1() Item { return Items()[1] }

// Arr gives an array of structs.
func Arr() [2]Item { return [2]Item(Items()) }

// ByOwner gives a map of structs.
func ByOwner() map[int]Item { return map[int]Item{0: Items()[0], 1: Items()[1]} }

// PtrItems gives a slice of pointers.
func PtrItems() []*Item {
	s := Items()
	return []*Item{&s[0], &s[1]}
}
