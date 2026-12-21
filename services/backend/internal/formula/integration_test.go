package formula

import (
	"testing"

	"github.com/texauhq/texau-v3-workflows/services/backend/internal/formula/lexer"
	"github.com/texauhq/texau-v3-workflows/services/backend/internal/formula/parser"
)

func TestSingleEqualsIntegration(t *testing.T) {
	tests := []struct {
		name      string
		formula   string
		wantError bool
	}{
		{
			name:      "IF with single equals",
			formula:   `IF({{column}} = "Bill", "Domestic", "International")`,
			wantError: false,
		},
		{
			name:      "IF with double equals (still works)",
			formula:   `IF({{column}} == "Bill", "Domestic", "International")`,
			wantError: false,
		},
		{
			name:      "Direct comparison with single equals",
			formula:   `{{age}} = 18`,
			wantError: false,
		},
		{
			name:      "Complex expression with single equals",
			formula:   `IF({{status}} = "active" && {{age}} >= 18, "Eligible", "Not Eligible")`,
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test lexer
			l := lexer.New(tt.formula)

			// Tokenize entire formula
			tokens := []lexer.Token{}
			for {
				tok := l.NextToken()
				if tok.Type == lexer.ILLEGAL {
					t.Fatalf("Lexer found ILLEGAL token: %v in formula: %s", tok, tt.formula)
				}
				if tok.Type == lexer.EOF {
					_ = append(tokens, tok)
					break
				}
				tokens = append(tokens, tok)
			}

			// Test parser
			l.Reset()
			p := parser.New(l)
			program := p.ParseProgram()

			if len(p.Errors()) > 0 {
				if !tt.wantError {
					t.Errorf("Parser errors for formula %q: %v", tt.formula, p.Errors())
				}
			} else if tt.wantError {
				t.Errorf("Expected parser error for formula %q, but got none", tt.formula)
			}

			if program == nil && !tt.wantError {
				t.Errorf("Parser returned nil program for formula: %s", tt.formula)
			}
		})
	}
}

func TestAmpersandIntegration(t *testing.T) {
	tests := []struct {
		name      string
		formula   string
		wantError bool
	}{
		{
			name:      "Ampersand concatenation",
			formula:   `{{first}} & " " & {{last}}`,
			wantError: false,
		},
		{
			name:      "Ampersand with IF",
			formula:   `IF({{status}} = "active", {{name}} & " (Active)", {{name}})`,
			wantError: false,
		},
		{
			name:      "CONCATENATE function",
			formula:   `CONCATENATE({{first}}, " ", {{last}})`,
			wantError: false,
		},
		{
			name:      "Mixed ampersand and function",
			formula:   `UPPER({{first}} & {{last}})`,
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Test lexer
			l := lexer.New(tt.formula)

			// Tokenize entire formula
			tokens := []lexer.Token{}
			for {
				tok := l.NextToken()
				if tok.Type == lexer.ILLEGAL {
					t.Fatalf("Lexer found ILLEGAL token: %v in formula: %s", tok, tt.formula)
				}
				if tok.Type == lexer.EOF {
					_ = append(tokens, tok)
					break
				}
				tokens = append(tokens, tok)
			}

			// Test parser
			l.Reset()
			p := parser.New(l)
			program := p.ParseProgram()

			if len(p.Errors()) > 0 {
				if !tt.wantError {
					t.Errorf("Parser errors for formula %q: %v", tt.formula, p.Errors())
				}
			} else if tt.wantError {
				t.Errorf("Expected parser error for formula %q, but got none", tt.formula)
			}

			if program == nil && !tt.wantError {
				t.Errorf("Parser returned nil program for formula: %s", tt.formula)
			}
		})
	}
}
