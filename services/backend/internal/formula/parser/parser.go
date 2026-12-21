package parser

import (
	pkglexer "github.com/texauhq/texau-v3-workflows/pkg/formula/lexer"
	pkgparser "github.com/texauhq/texau-v3-workflows/pkg/formula/parser"
)

type Parser = pkgparser.Parser
type Program = pkgparser.Program
type Expression = pkgparser.Expression
type Identifier = pkgparser.Identifier
type IntegerLiteral = pkgparser.IntegerLiteral
type FloatLiteral = pkgparser.FloatLiteral
type StringLiteral = pkgparser.StringLiteral
type BooleanLiteral = pkgparser.BooleanLiteral
type NullLiteral = pkgparser.NullLiteral
type PrefixExpression = pkgparser.PrefixExpression
type InfixExpression = pkgparser.InfixExpression
type IfExpression = pkgparser.IfExpression
type CallExpression = pkgparser.CallExpression
type DotExpression = pkgparser.DotExpression

func New(l *pkglexer.Lexer) *Parser {
	return pkgparser.New(l)
}
