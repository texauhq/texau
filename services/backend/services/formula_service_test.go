package services

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

func TestResolveLogicalFormulaGenerationContext(t *testing.T) {
	svc := &formulaService{}

	genCtx, err := svc.resolveFormulaGenerationContext(context.Background(), &requests.GenerateFormulaRequest{
		Prompt: "combine first and last name",
		AvailableColumns: map[string]string{
			"First Name": "first_name",
			"Last Name":  "last_name",
		},
	})
	if err != nil {
		t.Fatalf("resolveFormulaGenerationContext returned error: %v", err)
	}

	if got, want := genCtx.cleanedPrompt, "combine first and last name"; got != want {
		t.Fatalf("cleanedPrompt mismatch: got %q want %q", got, want)
	}
	if got, want := len(genCtx.columnInfo), 2; got != want {
		t.Fatalf("columnInfo length mismatch: got %d want %d", got, want)
	}
	if got, want := genCtx.columnInfo[0].Name, "first_name"; got != want {
		t.Fatalf("first column name mismatch: got %q want %q", got, want)
	}
	if got, want := genCtx.columnInfo[0].Description, "First Name"; got != want {
		t.Fatalf("first column description mismatch: got %q want %q", got, want)
	}
	if got, want := genCtx.columnInfo[0].Type, "unknown"; got != want {
		t.Fatalf("first column type mismatch: got %q want %q", got, want)
	}
	if got := genCtx.mapForReply("CONCAT({{first_name}}, {{last_name}})"); got != "CONCAT({{first_name}}, {{last_name}})" {
		t.Fatalf("mapForReply unexpectedly rewrote logical formula: got %q", got)
	}
	if got, want := genCtx.columnTypes["first_name"], ""; got != want {
		t.Fatalf("columnTypes[first_name] mismatch: got %q want %q", got, want)
	}
}

func TestResolveLogicalFormulaGenerationContextRejectsDuplicateCanonicalRefs(t *testing.T) {
	svc := &formulaService{}

	_, err := svc.resolveFormulaGenerationContext(context.Background(), &requests.GenerateFormulaRequest{
		Prompt: "combine names",
		AvailableColumns: map[string]string{
			"First Name":     "full_name_part",
			"Alternate Name": "full_name_part",
		},
	})
	if err == nil {
		t.Fatal("expected duplicate canonical ref error, got nil")
	}
	if !strings.Contains(err.Error(), "duplicate canonical formula ref") {
		t.Fatalf("unexpected error: %v", err)
	}

	var domainErr *backendErrors.DomainError
	if !errors.As(err, &domainErr) {
		t.Fatalf("expected DomainError, got %T", err)
	}
	if got, want := domainErr.Code, backendErrors.CodeValidationFailed; got != want {
		t.Fatalf("domain error code mismatch: got %q want %q", got, want)
	}
}
