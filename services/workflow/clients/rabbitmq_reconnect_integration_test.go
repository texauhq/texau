package clients

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

func TestBothWorkflowQueuesRecover(t *testing.T) {
	port := os.Getenv("TEST_RABBITMQ_PORT")
	if port == "" {
		t.Skip("requires a disposable local RabbitMQ broker")
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		t.Fatal("invalid TEST_RABBITMQ_PORT")
	}
	url := "amqp://127.0.0.1:" + port + "/"
	log := NewLogger(&entities.Config{LogLevel: "error"})
	stats := &retryLogCounter{}
	log.SetOutput(stats)
	name := "qa.reconnect." + time.Now().Format("150405.000000000")
	observer, err := amqp.Dial(url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = observer.Close() }()
	ch, err := observer.Channel()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ch.Close() }()
	defer func() {
		_, _ = ch.QueueDelete(name, false, false, false)
		_, _ = ch.QueueDelete(name+".priority", false, false, false)
	}()
	r, err := NewRabbitMQ(&entities.Config{RabbitMQURL: url, RabbitMQWorkflowQueue: name}, log)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	normal := r.ConsumeWithReconnectQueue(ctx, name)
	priorityCtx, stopPriority := context.WithCancel(ctx)
	defer stopPriority()
	priority := r.ConsumeWithReconnectQueue(priorityCtx, name+".priority")
	var old *amqp.Channel
	for round := 0; round < 3; round++ {
		for {
			if ctx.Err() != nil {
				t.Fatalf("round %d: queues failed to recover, %d retries", round, stats.failures.Load())
			}
			a, errA := ch.QueueDeclarePassive(name, true, false, false, false, nil)
			b, errB := ch.QueueDeclarePassive(name+".priority", true, false, false, false, nil)
			if errA == nil && errB == nil && a.Consumers == 1 && b.Consumers == 1 {
				break
			}
			time.Sleep(25 * time.Millisecond)
		}
		if old != nil {
			current := r.consumerChannel()
			r.reconnect(ctx, old)
			if r.consumerChannel() != current || current == old {
				t.Fatal("a stale reconnect replaced the active channel")
			}
		}
		for _, q := range []string{name, name + ".priority"} {
			if err := r.PublishToQueue(ctx, q, []byte(q)); err != nil {
				t.Fatal(err)
			}
		}
		for i, q := range []string{name, name + ".priority"} {
			delivery := normal
			if i == 1 {
				delivery = priority
			}
			select {
			case msg := <-delivery:
				if string(msg.Body) != q {
					t.Fatalf("round %d: unexpected message", round)
				}
				if err := msg.Ack(false); err != nil {
					t.Fatal(err)
				}
			case <-ctx.Done():
				t.Fatalf("round %d: timed out waiting for %s", round, q)
			}
		}
		if round < 2 {
			old = r.consumerChannel()
			if err := old.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if n := stats.failures.Load(); n > 2 {
		t.Fatalf("%d retries for two interruptions", n)
	}
	active := r.consumerChannel()
	stopPriority()
	select {
	case _, ok := <-priority:
		if ok {
			t.Fatal("unexpected priority delivery")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("idle priority consumer did not stop")
	}
	q, err := ch.QueueDeclarePassive(name+".priority", true, false, false, false, nil)
	if err != nil || q.Consumers != 0 || r.consumerChannel() != active || active.IsClosed() {
		t.Fatalf("cancelling priority should leave only the normal consumer: %v, %d priority consumers", err, q.Consumers)
	}
}
