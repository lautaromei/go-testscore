package c1

type Store interface {
	Get(id string) int
}

type Svc struct {
	store Store
}

func New(store Store) *Svc {
	return &Svc{store: store}
}

func (s *Svc) Do(id string) int {
	return s.store.Get(id)
}
