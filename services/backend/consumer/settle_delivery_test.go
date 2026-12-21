package consumer

import (
	"errors"
	"testing"

	amqp "github.com/rabbitmq/amqp091-go"
)

type fakeAck struct{ got string }

func (f *fakeAck) Ack(uint64, bool) error { f.got = "ack"; return nil }
func (f *fakeAck) Nack(_ uint64, _, requeue bool) error {
	f.got = map[bool]string{true: "requeue", false: "dead"}[requeue]
	return nil
}
func (f *fakeAck) Reject(uint64, bool) error { return nil }

func TestSettleDelivery(t *testing.T) {
	cases := []struct {
		name  string
		err   error
		redel bool
		want  string
	}{
		{"ok", nil, false, "ack"},
		{"transient first", errors.New("smtp down"), false, "requeue"},
		{"transient redelivered", errors.New("smtp down"), true, "dead"},
		{"permanent", errPermanent, false, "dead"},
	}
	for _, c := range cases {
		f := &fakeAck{}
		settleDelivery(&amqp.Delivery{Acknowledger: f, Redelivered: c.redel}, c.err)
		if f.got != c.want {
			t.Errorf("%s: got %s want %s", c.name, f.got, c.want)
		}
	}
}
