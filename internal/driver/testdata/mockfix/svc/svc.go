package svc

// Store is a collaborator interface consumed by New, so a test double that
// implements it is classified as a module double (IsDouble).
type Store interface {
	Get(id string) (int, error)
}

type Service struct{ s Store }

func New(s Store) *Service { return &Service{s} }

func (v *Service) Value(id string) (int, error) { return v.s.Get(id) }
