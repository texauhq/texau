package clients

import (
	"bytes"
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/texauhq/texau-v3-workflows/services/workflow/entities"
)

type retryLogCounter struct{ failures atomic.Int32 }

func TestRabbitMQCloseAfterConsumerStop(t *testing.T) {
	client := &RabbitMQClient{stopChan: make(chan struct{})}
	// Consumer.Stop and the service lifecycle both release the shared client.
	for range 2 {
		if err := client.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func (w *retryLogCounter) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("Failed to start consuming")) {
		w.failures.Add(1)
	}
	return len(p), nil
}

func TestConsumerWaitsForConcurrentReconnect(t *testing.T) {
	// The other queue owns recovery and has detached the broken channel.
	counter := &retryLogCounter{}
	logger := NewLogger(&entities.Config{LogLevel: "error"})
	logger.SetOutput(counter)
	client := &RabbitMQClient{Logger: logger, stopChan: make(chan struct{}), reconnecting: make(chan struct{})}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	done := client.ConsumeWithReconnectQueue(ctx, "run.priority")
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("waiting consumer did not stop when cancelled")
	}
	if attempts := counter.failures.Load(); attempts > 1 {
		t.Fatalf("unavailable channel triggered %d consume attempts during a single reconnect", attempts)
	}
}
