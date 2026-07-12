// Package shoptest holds the shared test doubles of the clean corpus, so
// coupling is an applicable (non-null) category for the shop tests.
package shoptest

import "example.com/cleancorpus/shop"

// SpyMailer records every Send call.
type SpyMailer struct {
	Sent []string
	Err  error
}

func (m *SpyMailer) Send(to, subject string) error {
	m.Sent = append(m.Sent, to+"|"+subject)
	return m.Err
}

// SpyRepo records saves and serves canned orders.
type SpyRepo struct {
	Saved  []shop.Order
	Orders map[string]shop.Order
}

func (r *SpyRepo) Save(o shop.Order) error {
	r.Saved = append(r.Saved, o)
	return nil
}

func (r *SpyRepo) Load(id string) (shop.Order, bool) {
	o, ok := r.Orders[id]
	return o, ok
}

// SpyAuditor records audit events.
type SpyAuditor struct {
	Events []string
}

func (a *SpyAuditor) Record(event string) {
	a.Events = append(a.Events, event)
}
