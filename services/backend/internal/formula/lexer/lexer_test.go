package lexer

import (
	"testing"
)

func TestLexer_SingleEqualsSign(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantType TokenType
	}{
		{
			name:     "single equals",
			input:    "=",
			wantType: EQ,
		},
		{
			name:     "double equals",
			input:    "==",
			wantType: EQ,
		},
		{
			name:     "single equals in expression",
			input:    "a = b",
			wantType: EQ, // The second token should be EQ
		},
		{
			name:     "double equals in expression",
			input:    "a == b",
			wantType: EQ, // The second token should be EQ
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := New(tt.input)

			// If input contains spaces, we need to get the second token
			if tt.input == "a = b" || tt.input == "a == b" {
				l.NextToken()        // Skip 'a'
				tok := l.NextToken() // Get the = or ==

				if tok.Type == ILLEGAL {
					t.Errorf("Single = should not be ILLEGAL, got token: %v", tok)
				}

				if tok.Type != tt.wantType {
					t.Errorf("Expected token type %v, got %v", tt.wantType, tok.Type)
				}
			} else {
				tok := l.NextToken()

				if tok.Type == ILLEGAL {
					t.Errorf("Token should not be ILLEGAL, got token: %v", tok)
				}

				if tok.Type != tt.wantType {
					t.Errorf("Expected token type %v, got %v", tt.wantType, tok.Type)
				}
			}
		})
	}
}

func TestLexer_FormulaWithSingleEquals(t *testing.T) {
	input := `IF({{column}} = "Bill", "Domestic", "International")`
	l := New(input)

	expectedTokens := []TokenType{
		IF,         // IF
		LPAREN,     // (
		COLUMN_REF, // {{column}}
		EQ,         // =
		STRING,     // "Bill"
		COMMA,      // ,
		STRING,     // "Domestic"
		COMMA,      // ,
		STRING,     // "International"
		RPAREN,     // )
		EOF,
	}

	for i, expected := range expectedTokens {
		tok := l.NextToken()

		if tok.Type == ILLEGAL {
			t.Fatalf("Token %d should not be ILLEGAL: %v", i, tok)
		}

		if tok.Type != expected {
			t.Errorf("Token %d: expected %v, got %v (literal: %q)", i, expected, tok.Type, tok.Literal)
		}
	}
}

func TestLexer_AmpersandOperator(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantType TokenType
	}{
		{
			name:     "single ampersand",
			input:    "&",
			wantType: AMPERSAND,
		},
		{
			name:     "double ampersand (AND)",
			input:    "&&",
			wantType: AND,
		},
		{
			name:     "concatenation expression",
			input:    `{{first}} & {{last}}`,
			wantType: AMPERSAND, // The third token should be AMPERSAND
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := New(tt.input)

			if tt.input == `{{first}} & {{last}}` {
				l.NextToken()        // Skip {{first}}
				tok := l.NextToken() // Get the &

				if tok.Type == ILLEGAL {
					t.Errorf("& should not be ILLEGAL, got token: %v", tok)
				}

				if tok.Type != tt.wantType {
					t.Errorf("Expected token type %v, got %v", tt.wantType, tok.Type)
				}
			} else {
				tok := l.NextToken()

				if tok.Type == ILLEGAL {
					t.Errorf("Token should not be ILLEGAL, got token: %v", tok)
				}

				if tok.Type != tt.wantType {
					t.Errorf("Expected token type %v, got %v", tt.wantType, tok.Type)
				}
			}
		})
	}
}
