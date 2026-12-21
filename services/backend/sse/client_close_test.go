package sse

import "testing"

// A broadcaster may still hold a client after Close; sending to it must not panic.
func TestSSEClientSendAfterCloseDoesNotPanic(t *testing.T) {
	c := &SSEClient{Channel: make(chan []byte, 1), Done: make(chan bool)}
	close(c.Done)
	c.Close()
	if !c.IsClosed() {
		t.Fatal("client must report closed")
	}
	select {
	case c.Channel <- []byte("x"):
	case <-c.Done:
	}
}
