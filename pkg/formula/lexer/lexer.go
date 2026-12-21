package lexer

import (
	"strings"
)

// Lexer tokenizes formula strings
type Lexer struct {
	input         string
	position      int  // current position in input (points to current char)
	readPosition  int  // current reading position in input (after current char)
	ch            byte // current char under examination
	line          int  // current line number
	column        int  // current column number
	previousToken TokenType
}

// New creates a new lexer instance
func New(input string) *Lexer {
	l := &Lexer{
		input:  input,
		line:   1,
		column: 0,
	}
	l.readChar()
	return l
}

// Reset resets the lexer to the beginning of the input
func (l *Lexer) Reset() {
	l.position = 0
	l.readPosition = 0
	l.line = 1
	l.column = 0
	l.previousToken = EOF
	l.readChar()
}

// readChar reads the next character and advances position
func (l *Lexer) readChar() {
	if l.readPosition >= len(l.input) {
		l.ch = 0 // ASCII NUL character represents EOF
	} else {
		l.ch = l.input[l.readPosition]
	}
	l.position = l.readPosition
	l.readPosition++

	if l.ch == '\n' {
		l.line++
		l.column = 0
	} else {
		l.column++
	}
}

// peekChar returns next character without advancing position
func (l *Lexer) peekChar() byte {
	if l.readPosition >= len(l.input) {
		return 0
	}
	return l.input[l.readPosition]
}

// NextToken scans and returns the next token
func (l *Lexer) NextToken() Token {
	tok := l.nextToken()
	l.previousToken = tok.Type
	return tok
}

func (l *Lexer) nextToken() Token {
	var tok Token

	l.skipWhitespace()

	tok.Position = l.position
	tok.Line = l.line
	tok.Column = l.column

	switch l.ch {
	case '=':
		if l.peekChar() == '=' {
			ch := l.ch
			l.readChar()
			tok = Token{Type: EQ, Literal: string(ch) + string(l.ch), Position: tok.Position, Line: tok.Line, Column: tok.Column}
		} else {
			// Allow single = as an alias for == (common in many languages for comparison)
			tok = Token{Type: EQ, Literal: string(l.ch), Position: tok.Position, Line: tok.Line, Column: tok.Column}
		}
	case '!':
		if l.peekChar() == '=' {
			ch := l.ch
			l.readChar()
			tok = Token{Type: NE, Literal: string(ch) + string(l.ch), Position: tok.Position, Line: tok.Line, Column: tok.Column}
		} else {
			tok = newToken(NOT, l.ch, tok.Position, tok.Line, tok.Column)
		}
	case '<':
		if l.peekChar() == '=' {
			ch := l.ch
			l.readChar()
			tok = Token{Type: LE, Literal: string(ch) + string(l.ch), Position: tok.Position, Line: tok.Line, Column: tok.Column}
		} else {
			tok = newToken(LT, l.ch, tok.Position, tok.Line, tok.Column)
		}
	case '>':
		if l.peekChar() == '=' {
			ch := l.ch
			l.readChar()
			tok = Token{Type: GE, Literal: string(ch) + string(l.ch), Position: tok.Position, Line: tok.Line, Column: tok.Column}
		} else {
			tok = newToken(GT, l.ch, tok.Position, tok.Line, tok.Column)
		}
	case '&':
		if l.peekChar() == '&' {
			ch := l.ch
			l.readChar()
			tok = Token{Type: AND, Literal: string(ch) + string(l.ch), Position: tok.Position, Line: tok.Line, Column: tok.Column}
		} else {
			// Single & is used for string concatenation (like Excel)
			tok = newToken(AMPERSAND, l.ch, tok.Position, tok.Line, tok.Column)
		}
	case '|':
		if l.peekChar() == '|' {
			ch := l.ch
			l.readChar()
			tok = Token{Type: OR, Literal: string(ch) + string(l.ch), Position: tok.Position, Line: tok.Line, Column: tok.Column}
		} else {
			tok = newToken(ILLEGAL, l.ch, tok.Position, tok.Line, tok.Column)
		}
	case '+':
		tok = newToken(PLUS, l.ch, tok.Position, tok.Line, tok.Column)
	case '-':
		tok = newToken(MINUS, l.ch, tok.Position, tok.Line, tok.Column)
	case '*':
		tok = newToken(MULTIPLY, l.ch, tok.Position, tok.Line, tok.Column)
	case '/':
		if l.peekChar() == '/' {
			// Line comment
			l.skipLineComment()
			return l.NextToken()
		}
		tok = newToken(DIVIDE, l.ch, tok.Position, tok.Line, tok.Column)
	case '%':
		tok = newToken(MODULO, l.ch, tok.Position, tok.Line, tok.Column)
	case '^':
		tok = newToken(POWER, l.ch, tok.Position, tok.Line, tok.Column)
	case ',':
		tok = newToken(COMMA, l.ch, tok.Position, tok.Line, tok.Column)
	case '(':
		tok = newToken(LPAREN, l.ch, tok.Position, tok.Line, tok.Column)
	case ')':
		tok = newToken(RPAREN, l.ch, tok.Position, tok.Line, tok.Column)
	case '[':
		tok = newToken(LBRACKET, l.ch, tok.Position, tok.Line, tok.Column)
	case ']':
		tok = newToken(RBRACKET, l.ch, tok.Position, tok.Line, tok.Column)
	case '.':
		tok = newToken(DOT, l.ch, tok.Position, tok.Line, tok.Column)
	case '"':
		tok.Type = STRING
		tok.Literal = l.readString('"')
	case '\'':
		tok.Type = STRING
		tok.Literal = l.readString('\'')
	case '{':
		if l.peekChar() == '{' {
			// Column reference {{column_name}}
			tok.Type = COLUMN_REF
			tok.Literal = l.readColumnReference()
			return tok
		} else {
			tok = newToken(LBRACE, l.ch, tok.Position, tok.Line, tok.Column)
		}
	case '}':
		tok = newToken(RBRACE, l.ch, tok.Position, tok.Line, tok.Column)
	case 0:
		tok.Literal = ""
		tok.Type = EOF
	default:
		if isLetter(l.ch) {
			tok.Literal = l.readIdentifier()
			tok.Type = l.lookupIdentWithLookahead(tok.Literal)
			return tok
		} else if isDigit(l.ch) {
			tok.Type, tok.Literal = l.readNumber()
			return tok
		} else {
			tok = newToken(ILLEGAL, l.ch, tok.Position, tok.Line, tok.Column)
		}
	}

	l.readChar()
	return tok
}

// newToken creates a new token
func newToken(tokenType TokenType, ch byte, pos, line, col int) Token {
	return Token{Type: tokenType, Literal: string(ch), Position: pos, Line: line, Column: col}
}

// readIdentifier reads identifier or keyword
func (l *Lexer) readIdentifier() string {
	position := l.position
	for isLetter(l.ch) || isDigit(l.ch) || l.ch == '_' {
		l.readChar()
	}
	return l.input[position:l.position]
}

// readNumber reads integer or floating point number
func (l *Lexer) readNumber() (TokenType, string) {
	position := l.position
	tokenType := INT

	for isDigit(l.ch) {
		l.readChar()
	}

	// Check for decimal point
	if l.ch == '.' && isDigit(l.peekChar()) {
		tokenType = FLOAT
		l.readChar()
		for isDigit(l.ch) {
			l.readChar()
		}
	}

	// Check for scientific notation
	if l.ch == 'e' || l.ch == 'E' {
		tokenType = FLOAT
		l.readChar()
		if l.ch == '+' || l.ch == '-' {
			l.readChar()
		}
		for isDigit(l.ch) {
			l.readChar()
		}
	}

	return tokenType, l.input[position:l.position]
}

// readString reads a quoted string literal delimited by quote ('"' or '\”).
func (l *Lexer) readString(quote byte) string {
	var out strings.Builder
	for {
		l.readChar()
		if l.ch == 0 {
			// Unterminated string - EOF reached before closing quote
			break
		}
		if l.ch == '\\' {
			next := l.peekChar()
			if next == quote || next == '\\' {
				l.readChar()
				out.WriteByte(l.ch)
				continue
			}
		}
		if l.ch == quote {
			// Found closing quote (not escaped)
			break
		}
		out.WriteByte(l.ch)
	}
	return out.String()
}

// readColumnReference reads column reference {{column_name}}
func (l *Lexer) readColumnReference() string {
	position := l.position
	// Skip first {
	l.readChar()
	// Skip second {
	l.readChar()

	// Read until }}
	for {
		if l.ch == '}' && l.peekChar() == '}' {
			l.readChar() // consume first }
			l.readChar() // consume second }
			break
		}
		if l.ch == 0 {
			break
		}
		l.readChar()
	}
	return l.input[position:l.position]
}

// skipWhitespace skips whitespace characters
func (l *Lexer) skipWhitespace() {
	for l.ch == ' ' || l.ch == '\t' || l.ch == '\n' || l.ch == '\r' {
		l.readChar()
	}
}

// skipLineComment skips line comments
func (l *Lexer) skipLineComment() {
	for l.ch != '\n' && l.ch != 0 {
		l.readChar()
	}
}

// isLetter checks if character is a letter
func isLetter(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

// isDigit checks if character is a digit
func isDigit(ch byte) bool {
	return '0' <= ch && ch <= '9'
}

// Keywords map
var keywords = map[string]TokenType{
	"if":    IF,
	"true":  TRUE,
	"false": FALSE,
	"null":  NULL,
	"group": GROUP,
	"by":    BY,
	"order": ORDER,
	"limit": LIMIT,
	"desc":  DESC,
	"asc":   ASC,
}

// lookupIdentWithLookahead resolves AND/OR as infix operators after an operand,
// even when the right operand starts with a parenthesized expression.
func (l *Lexer) lookupIdentWithLookahead(ident string) TokenType {
	lower := strings.ToLower(ident)
	if lower == "and" || lower == "or" {
		switch l.previousToken {
		case IDENT, INT, FLOAT, STRING, BOOLEAN, TRUE, FALSE, NULL, COLUMN_REF, RPAREN, RBRACKET:
			if lower == "and" {
				return AND
			}
			return OR
		}
		if l.nextNonWhitespaceChar() != '(' {
			if lower == "and" {
				return AND
			}
			return OR
		}
		return IDENT
	}
	return lookupIdent(ident)
}

func (l *Lexer) nextNonWhitespaceChar() byte {
	for i := l.position; i < len(l.input); i++ {
		ch := l.input[i]
		if ch != ' ' && ch != '\t' && ch != '\n' && ch != '\r' {
			return ch
		}
	}
	return 0
}

// lookupIdent checks if identifier is a keyword
func lookupIdent(ident string) TokenType {
	if tok, ok := keywords[strings.ToLower(ident)]; ok {
		return tok
	}
	return IDENT
}
