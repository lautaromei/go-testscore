// Package mailertest holds shared doubles for the mailer package. Its name ends
// in "test", the footest convention, so every type it declares is a double
// candidate regardless of file suffix.
package mailertest

import "mailer"

// SpySender records every message it is asked to send: a slice field written by
// its interface method makes it a spy, not a plain stub.
type SpySender struct { // want SpySender:"^double spy$"
	Sent []mailer.Message
	Err  error
}

func (s *SpySender) Send(m mailer.Message) error {
	s.Sent = append(s.Sent, m)
	return s.Err
}

// Config is a data fixture living in the same package: it implements no consumed
// interface, so it must not be marked a double.
type Config struct {
	Retries int
	Labels  []string
}
