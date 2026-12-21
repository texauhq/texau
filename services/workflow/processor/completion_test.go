package workflow

import (
	"context"
	"testing"
)

func TestNoHostedUsagePublisher(t *testing.T) {
	type publisher interface {
		publishUsageEvents(context.Context, string, string, string, string, string, map[string]int64, bool, *string)
	}
	if _, ok := any(&WorkflowExecutor{}).(publisher); ok {
		t.Fatal("self-host has no usage consumer")
	}
}
