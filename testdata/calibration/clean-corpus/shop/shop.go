// Package shop is a small order service with injectable collaborators, shaped
// like the code the tool's target users write. Clean corpus: no seeded traps.
package shop

import "errors"

var ErrEmptyOrder = errors.New("order has no items")

// Mailer is the notification dependency tests replace with a double.
type Mailer interface {
	Send(to, subject string) error
}

// Repo persists orders; tests replace it with a double.
type Repo interface {
	Save(o Order) error
	Load(id string) (Order, bool)
}

// Auditor records audit events; tests replace it with a double.
type Auditor interface {
	Record(event string)
}

type Order struct {
	ID    string
	Items []string
	Total int
}

type Service struct {
	repo    Repo
	mailer  Mailer
	auditor Auditor
}

func New(repo Repo, mailer Mailer, auditor Auditor) *Service {
	return &Service{repo: repo, mailer: mailer, auditor: auditor}
}

// Place stores the order, notifies the buyer and audits the event.
func (s *Service) Place(o Order, buyer string) (Order, error) {
	if len(o.Items) == 0 {
		return Order{}, ErrEmptyOrder
	}
	o.Total = len(o.Items) * 10
	if err := s.repo.Save(o); err != nil {
		return Order{}, err
	}
	if err := s.mailer.Send(buyer, "order "+o.ID); err != nil {
		return Order{}, err
	}
	s.auditor.Record("placed:" + o.ID)
	return o, nil
}
