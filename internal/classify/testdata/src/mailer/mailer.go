package mailer

// Message is a plain value passed around; it is not an interface.
type Message struct {
	To   string
	Body string
}

// Sender is the port the queue depends on.
type Sender interface {
	Send(m Message) error
}

// Queue is the system under test.
type Queue struct {
	sender Sender
}

// NewQueue consumes Sender: this marks Sender as a consumed interface.
func NewQueue(s Sender) *Queue {
	return &Queue{sender: s}
}

func (q *Queue) Flush(m Message) error {
	return q.sender.Send(m)
}
