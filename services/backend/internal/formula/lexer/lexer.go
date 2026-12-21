package lexer

import pkglexer "github.com/texauhq/texau-v3-workflows/pkg/formula/lexer"

type TokenType = pkglexer.TokenType
type Token = pkglexer.Token
type Lexer = pkglexer.Lexer

const (
	ILLEGAL    = pkglexer.ILLEGAL
	EOF        = pkglexer.EOF
	COMMENT    = pkglexer.COMMENT
	IDENT      = pkglexer.IDENT
	INT        = pkglexer.INT
	FLOAT      = pkglexer.FLOAT
	STRING     = pkglexer.STRING
	BOOLEAN    = pkglexer.BOOLEAN
	PLUS       = pkglexer.PLUS
	MINUS      = pkglexer.MINUS
	MULTIPLY   = pkglexer.MULTIPLY
	DIVIDE     = pkglexer.DIVIDE
	MODULO     = pkglexer.MODULO
	POWER      = pkglexer.POWER
	AMPERSAND  = pkglexer.AMPERSAND
	EQ         = pkglexer.EQ
	NE         = pkglexer.NE
	LT         = pkglexer.LT
	LE         = pkglexer.LE
	GT         = pkglexer.GT
	GE         = pkglexer.GE
	AND        = pkglexer.AND
	OR         = pkglexer.OR
	NOT        = pkglexer.NOT
	COMMA      = pkglexer.COMMA
	LPAREN     = pkglexer.LPAREN
	RPAREN     = pkglexer.RPAREN
	LBRACE     = pkglexer.LBRACE
	RBRACE     = pkglexer.RBRACE
	LBRACKET   = pkglexer.LBRACKET
	RBRACKET   = pkglexer.RBRACKET
	DOT        = pkglexer.DOT
	IF         = pkglexer.IF
	THEN       = pkglexer.THEN
	ELSE       = pkglexer.ELSE
	TRUE       = pkglexer.TRUE
	FALSE      = pkglexer.FALSE
	NULL       = pkglexer.NULL
	GROUP      = pkglexer.GROUP
	BY         = pkglexer.BY
	ORDER      = pkglexer.ORDER
	LIMIT      = pkglexer.LIMIT
	DESC       = pkglexer.DESC
	ASC        = pkglexer.ASC
	COLUMN_REF = pkglexer.COLUMN_REF
)

func New(input string) *Lexer {
	return pkglexer.New(input)
}
