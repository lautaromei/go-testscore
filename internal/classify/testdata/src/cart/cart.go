package cart

// Store is the interface the cart depends on. A white-box test double in this
// package that implements Store is the classic hand-rolled double.
type Store interface {
	Save(id string) error
	Load(id string) (int, error)
}

// Cart is the system under test.
type Cart struct {
	store Store
}

// New consumes Store as a constructor parameter: this is what marks Store as a
// "consumed interface" of the module.
func New(s Store) *Cart {
	return &Cart{store: s}
}

func (c *Cart) Add(id string) error {
	return c.store.Save(id)
}
