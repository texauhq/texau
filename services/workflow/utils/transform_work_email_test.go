package utils

import "testing"

// Work Email Finder (migration 0058) maps AI Ark domainType to email_status.
func TestApplyTransforms_WorkEmailStatus(t *testing.T) {
	tf := []interface{}{map[string]interface{}{"function": "IF('CATCH_ALL','catch_all','valid')"}}
	if got := ApplyTransforms("CATCH_ALL", tf); got != "catch_all" {
		t.Fatalf("CATCH_ALL: got %q", got)
	}
	if got := ApplyTransforms("SMTP", tf); got != "valid" {
		t.Fatalf("SMTP: got %q", got)
	}
}
