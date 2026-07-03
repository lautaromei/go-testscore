// Package calctest owns the test double for calc.Store, in a sibling package that
// does not import calc — so its classification depends on the module-wide
// consumed-interface set, not on local imports.
package calctest

type StoreDouble struct {
	data  map[string]int
	calls []string
}

func NewStore(data map[string]int) *StoreDouble {
	return &StoreDouble{data: data}
}

func (d *StoreDouble) Get(id string) (int, bool) {
	d.calls = append(d.calls, id)
	v, ok := d.data[id]
	return v, ok
}

func (d *StoreDouble) Calls() []string {
	return d.calls
}
