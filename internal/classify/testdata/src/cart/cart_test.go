package cart

import "testing"

// fakeStore is a hand-rolled double declared in a _test.go file. It implements
// the consumed Store interface with no interaction recording, so it is a plain
// double, not a spy.
type fakeStore struct { // want fakeStore:"^double$"
	items map[string]int
}

func (f *fakeStore) Save(id string) error        { return nil }
func (f *fakeStore) Load(id string) (int, error) { return f.items[id], nil }

// dataFixture is test data, not a double: it implements no consumed interface.
type dataFixture struct {
	name string
	qty  int
}

func TestNew(t *testing.T) {
	c := New(&fakeStore{items: map[string]int{}})
	if err := c.Add("x"); err != nil {
		t.Fatalf("add: %v", err)
	}
	_ = dataFixture{name: "x", qty: 1}
}

// Regression: following the assignment for values reaches append's values
// argument and therefore the same assignment again. Origin flow must terminate.
func TestSelfReferentialAssignment(t *testing.T) {
	var values []int
	values = append(values, 1)
	if len(values) != 1 {
		t.Errorf("values = %v", values)
	}
}
