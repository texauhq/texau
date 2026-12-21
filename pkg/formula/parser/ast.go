package parser

import (
	"fmt"
	"strings"

	"github.com/texauhq/texau-v3-workflows/pkg/formula/lexer"
)

// Node represents any node in the AST
type Node interface {
	String() string
	Type() string
	GetToken() lexer.Token
}

// Expression represents expressions that produce values
type Expression interface {
	Node
	expressionNode()
}

// Program represents the root of every AST
type Program struct {
	Expressions []Expression
	Token       lexer.Token
}

func (p *Program) String() string {
	var out strings.Builder
	for _, expr := range p.Expressions {
		out.WriteString(expr.String())
	}
	return out.String()
}

func (p *Program) Type() string {
	return "Program"
}

func (p *Program) GetToken() lexer.Token {
	return p.Token
}

// Identifier represents variable names and column references
type Identifier struct {
	Token             lexer.Token
	Value             string
	IsColumnReference bool
}

func (i *Identifier) expressionNode() {}
func (i *Identifier) String() string {
	if i.IsColumnReference {
		return fmt.Sprintf("{{%s}}", i.Value)
	}
	return i.Value
}
func (i *Identifier) Type() string          { return "Identifier" }
func (i *Identifier) GetToken() lexer.Token { return i.Token }

// IntegerLiteral represents integer values
type IntegerLiteral struct {
	Token lexer.Token
	Value int64
}

func (il *IntegerLiteral) expressionNode()       {}
func (il *IntegerLiteral) String() string        { return il.Token.Literal }
func (il *IntegerLiteral) Type() string          { return "IntegerLiteral" }
func (il *IntegerLiteral) GetToken() lexer.Token { return il.Token }

// FloatLiteral represents floating point values
type FloatLiteral struct {
	Token lexer.Token
	Value float64
}

func (fl *FloatLiteral) expressionNode()       {}
func (fl *FloatLiteral) String() string        { return fl.Token.Literal }
func (fl *FloatLiteral) Type() string          { return "FloatLiteral" }
func (fl *FloatLiteral) GetToken() lexer.Token { return fl.Token }

// StringLiteral represents string values
type StringLiteral struct {
	Token lexer.Token
	Value string
}

func (sl *StringLiteral) expressionNode()       {}
func (sl *StringLiteral) String() string        { return fmt.Sprintf("\"%s\"", sl.Value) }
func (sl *StringLiteral) Type() string          { return "StringLiteral" }
func (sl *StringLiteral) GetToken() lexer.Token { return sl.Token }

// BooleanLiteral represents boolean values
type BooleanLiteral struct {
	Token lexer.Token
	Value bool
}

func (bl *BooleanLiteral) expressionNode()       {}
func (bl *BooleanLiteral) String() string        { return bl.Token.Literal }
func (bl *BooleanLiteral) Type() string          { return "BooleanLiteral" }
func (bl *BooleanLiteral) GetToken() lexer.Token { return bl.Token }

// NullLiteral represents null values
type NullLiteral struct {
	Token lexer.Token
}

func (nl *NullLiteral) expressionNode()       {}
func (nl *NullLiteral) String() string        { return "null" }
func (nl *NullLiteral) Type() string          { return "NullLiteral" }
func (nl *NullLiteral) GetToken() lexer.Token { return nl.Token }

// PrefixExpression represents expressions like !true, -5
type PrefixExpression struct {
	Token    lexer.Token
	Operator string
	Right    Expression
}

func (pe *PrefixExpression) expressionNode() {}
func (pe *PrefixExpression) String() string {
	var out strings.Builder
	out.WriteString("(")
	out.WriteString(pe.Operator)
	out.WriteString(pe.Right.String())
	out.WriteString(")")
	return out.String()
}
func (pe *PrefixExpression) Type() string          { return "PrefixExpression" }
func (pe *PrefixExpression) GetToken() lexer.Token { return pe.Token }

// InfixExpression represents expressions like 1 + 2, a == b
type InfixExpression struct {
	Token    lexer.Token
	Left     Expression
	Operator string
	Right    Expression
}

func (ie *InfixExpression) expressionNode() {}
func (ie *InfixExpression) String() string {
	var out strings.Builder
	out.WriteString("(")
	out.WriteString(ie.Left.String())
	out.WriteString(" " + ie.Operator + " ")
	out.WriteString(ie.Right.String())
	out.WriteString(")")
	return out.String()
}
func (ie *InfixExpression) Type() string          { return "InfixExpression" }
func (ie *InfixExpression) GetToken() lexer.Token { return ie.Token }

// IfExpression represents conditional expressions
type IfExpression struct {
	Token       lexer.Token
	Condition   Expression
	Consequence Expression
	Alternative Expression
}

func (ie *IfExpression) expressionNode() {}
func (ie *IfExpression) String() string {
	var out strings.Builder
	out.WriteString("if(")
	out.WriteString(ie.Condition.String())
	out.WriteString(", ")
	out.WriteString(ie.Consequence.String())
	if ie.Alternative != nil {
		out.WriteString(", ")
		out.WriteString(ie.Alternative.String())
	}
	out.WriteString(")")
	return out.String()
}
func (ie *IfExpression) Type() string          { return "IfExpression" }
func (ie *IfExpression) GetToken() lexer.Token { return ie.Token }

// CallExpression represents function calls
type CallExpression struct {
	Token     lexer.Token
	Function  Expression
	Arguments []Expression
}

func (ce *CallExpression) expressionNode() {}
func (ce *CallExpression) String() string {
	var out strings.Builder
	var args []string
	for _, a := range ce.Arguments {
		args = append(args, a.String())
	}
	out.WriteString(ce.Function.String())
	out.WriteString("(")
	out.WriteString(strings.Join(args, ", "))
	out.WriteString(")")
	return out.String()
}
func (ce *CallExpression) Type() string          { return "CallExpression" }
func (ce *CallExpression) GetToken() lexer.Token { return ce.Token }

// DotExpression represents property access like object.property
type DotExpression struct {
	Token    lexer.Token
	Left     Expression
	Property Expression
}

func (de *DotExpression) expressionNode() {}
func (de *DotExpression) String() string {
	var out strings.Builder
	out.WriteString("(")
	out.WriteString(de.Left.String())
	out.WriteString(".")
	out.WriteString(de.Property.String())
	out.WriteString(")")
	return out.String()
}
func (de *DotExpression) Type() string          { return "DotExpression" }
func (de *DotExpression) GetToken() lexer.Token { return de.Token }
