package cml

type Store interface {
	Get(id string) int
}

type Svc struct{ s Store }

func New(s Store) *Svc  { return &Svc{s} }
func (v *Svc) Do(id string) int { return v.s.Get(id) }
