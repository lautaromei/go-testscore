package calc

// Store is the dependency the Service consumes; it is the interface a test double
// stands in for.
type Store interface {
	Get(id string) (int, bool)
}

type Service struct {
	store Store
}

func New(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Total(id string) int {
	v, ok := s.store.Get(id)
	if !ok {
		return 0
	}
	return v * 2
}
