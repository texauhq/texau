package lexer

import "fmt"

// TokenType represents the type of a token
type TokenType int

const (
	// Special tokens
	ILLEGAL TokenType = iota
	EOF
	COMMENT

	// Identifiers and literals
	IDENT   // variable names, column names
	INT     // integers
	FLOAT   // floating point numbers
	STRING  // string literals
	BOOLEAN // true, false

	// Operators
	PLUS      // +
	MINUS     // -
	MULTIPLY  // *
	DIVIDE    // /
	MODULO    // %
	POWER     // ^
	AMPERSAND // & (string concatenation, like Excel)

	// Comparison operators
	EQ // ==
	NE // !=
	LT // <
	LE // <=
	GT // >
	GE // >=

	// Logical operators
	AND // &&
	OR  // ||
	NOT // !

	// Delimiters
	COMMA    // ,
	LPAREN   // (
	RPAREN   // )
	LBRACE   // {
	RBRACE   // }
	LBRACKET // [
	RBRACKET // ]
	DOT      // .

	// Keywords
	IF    // if
	THEN  // then (optional)
	ELSE  // else (optional)
	TRUE  // true
	FALSE // false
	NULL  // null
	GROUP // GROUP
	BY    // BY
	ORDER // ORDER
	LIMIT // LIMIT
	DESC  // DESC
	ASC   // ASC

	// Column reference
	COLUMN_REF // {{column_name}}
)

// Token represents a single token
type Token struct {
	Type     TokenType
	Literal  string
	Position int
	Line     int
	Column   int
}

// String returns string representation of token type
func (t TokenType) String() string {
	switch t {
	case ILLEGAL:
		return "ILLEGAL"
	case EOF:
		return "EOF"
	case IDENT:
		return "IDENT"
	case INT:
		return "INT"
	case FLOAT:
		return "FLOAT"
	case STRING:
		return "STRING"
	case BOOLEAN:
		return "BOOLEAN"
	case PLUS:
		return "PLUS"
	case MINUS:
		return "MINUS"
	case MULTIPLY:
		return "MULTIPLY"
	case DIVIDE:
		return "DIVIDE"
	case MODULO:
		return "MODULO"
	case POWER:
		return "POWER"
	case AMPERSAND:
		return "AMPERSAND"
	case EQ:
		return "EQ"
	case NE:
		return "NE"
	case LT:
		return "LT"
	case LE:
		return "LE"
	case GT:
		return "GT"
	case GE:
		return "GE"
	case AND:
		return "AND"
	case OR:
		return "OR"
	case NOT:
		return "NOT"
	case COMMA:
		return "COMMA"
	case LPAREN:
		return "LPAREN"
	case RPAREN:
		return "RPAREN"
	case LBRACE:
		return "LBRACE"
	case RBRACE:
		return "RBRACE"
	case LBRACKET:
		return "LBRACKET"
	case RBRACKET:
		return "RBRACKET"
	case DOT:
		return "DOT"
	case IF:
		return "IF"
	case TRUE:
		return "TRUE"
	case FALSE:
		return "FALSE"
	case NULL:
		return "NULL"
	case GROUP:
		return "GROUP"
	case BY:
		return "BY"
	case ORDER:
		return "ORDER"
	case LIMIT:
		return "LIMIT"
	case DESC:
		return "DESC"
	case ASC:
		return "ASC"
	case COLUMN_REF:
		return "COLUMN_REF"
	default:
		return "UNKNOWN"
	}
}

// String returns string representation of token for debugging
func (t Token) String() string {
	return fmt.Sprintf("{Type: %s, Literal: %q, Pos: %d, Line: %d, Col: %d}",
		t.Type, t.Literal, t.Position, t.Line, t.Column)
}
