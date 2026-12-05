// Package mutator finds the places of an Apex parse tree that can be
// changed and the text each one is replaced with.  It is a port of
// src/mutator of apex-mutation-testing 1.8.0 over the parse tree of
// github.com/octoberswimmer/apexfmt/parser.
package mutator

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
	"github.com/octoberswimmer/apexfmt/parser"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Mutation is one change of the source: the tokens from Start to End are
// replaced with Replacement.
type Mutation struct {
	// Name is the name of the mutator, such as "ArithmeticOperatorMutator".
	Name  string
	Start antlr.Token
	End   antlr.Token
	// Text is the text of the replaced nodes without whitespace.
	Text        string
	Replacement string
}

// Mutator is a set of hooks of the tree walk that record mutations.  Each
// mutator implements the hook interfaces of the rules it changes.
type Mutator interface {
	attach(sink *[]*Mutation, coveredLines map[int]bool)
}

// base is the part shared by all mutators.
type base struct {
	name     string
	registry *apextype.Registry
	sink     *[]*Mutation
	// coveredLines is nil until the listener sets it.
	coveredLines map[int]bool
	local        []*Mutation
}

func newBase(name string, registry *apextype.Registry) base {
	b := base{name: name, registry: registry}
	return b
}

func (b *base) attach(sink *[]*Mutation, coveredLines map[int]bool) {
	b.sink = sink
	b.coveredLines = coveredLines
}

func (b *base) create(start, end antlr.Token, text, replacement string) {
	mutation := &Mutation{Name: b.name, Start: start, End: end, Text: text, Replacement: replacement}
	if b.sink == nil {
		b.local = append(b.local, mutation)
		return
	}
	*b.sink = append(*b.sink, mutation)
}

func (b *base) createFromRule(ctx antlr.ParserRuleContext, replacement string) {
	if ctx.GetStart() != nil && ctx.GetStop() != nil {
		b.create(ctx.GetStart(), ctx.GetStop(), ctx.GetText(), replacement)
	}
}

func (b *base) createFromTerminal(node antlr.TerminalNode, replacement string) {
	if node.GetSymbol() != nil {
		b.create(node.GetSymbol(), node.GetSymbol(), node.GetText(), replacement)
	}
}

// isNonNumericContext reports whether an operand of a binary expression is
// a string literal or has a type that is known and not numeric.
func (b *base) isNonNumericContext(ctx antlr.ParserRuleContext) bool {
	left := textOf(ctx.GetChild(0))
	right := textOf(ctx.GetChild(2))
	if strings.Contains(left, "'") || strings.Contains(right, "'") {
		return true
	}
	if b.registry == nil {
		return false
	}
	method, ok := enclosingMethodName(ctx)
	if !ok {
		return false
	}
	return !b.registry.IsNumericOperand(method, left) || !b.registry.IsNumericOperand(method, right)
}

func textOf(tree antlr.Tree) string {
	if node, ok := tree.(antlr.ParseTree); ok {
		return node.GetText()
	}
	return ""
}

func asRule(tree antlr.Tree) (antlr.ParserRuleContext, bool) {
	rule, ok := tree.(antlr.ParserRuleContext)
	return rule, ok
}

func asTerminal(tree antlr.Tree) (antlr.TerminalNode, bool) {
	node, ok := tree.(antlr.TerminalNode)
	return node, ok
}

// enclosingMethodName returns the name of the method declaration that
// contains ctx.  Constructors and property accessors are not method
// declarations.
func enclosingMethodName(ctx antlr.Tree) (string, bool) {
	for current := ctx.GetParent(); current != nil; current = current.GetParent() {
		if method, ok := current.(*parser.MethodDeclarationContext); ok {
			if method.GetChildCount() < 2 {
				return "", false
			}
			name := textOf(method.GetChild(1))
			return name, name != ""
		}
	}
	return "", false
}

func isInsideReturnStatement(ctx antlr.Tree) bool {
	for current := ctx.GetParent(); current != nil; current = current.GetParent() {
		if _, ok := current.(*parser.ReturnStatementContext); ok {
			return true
		}
	}
	return false
}

func isInsideThrowStatement(ctx antlr.Tree) bool {
	for current := ctx.GetParent(); current != nil; current = current.GetParent() {
		if _, ok := current.(*parser.ThrowStatementContext); ok {
			return true
		}
	}
	return false
}

// dotMethodCall is a call of a method on a receiver whose name is the name
// of a method of the class.
type dotMethodCall struct {
	call            *parser.DotMethodCallContext
	methodName      string
	enclosingMethod string
	returnType      apextype.Resolved
}

// resolveDotMethodCall reads a dot expression that ends with a method
// call.  The return type is that of the method of the class with the same
// name, whatever the type of the receiver.
func resolveDotMethodCall(ctx antlr.ParserRuleContext, registry *apextype.Registry) (dotMethodCall, bool) {
	count := ctx.GetChildCount()
	if count < 3 {
		return dotMethodCall{}, false
	}
	call, ok := ctx.GetChild(count - 1).(*parser.DotMethodCallContext)
	if !ok || call.GetChildCount() < 3 {
		return dotMethodCall{}, false
	}
	methodName := textOf(call.GetChild(0))
	enclosing, ok := enclosingMethodName(ctx)
	if !ok {
		return dotMethodCall{}, false
	}
	returnType, ok := registry.ResolveExpression(enclosing, methodName+"()")
	if !ok {
		return dotMethodCall{}, false
	}
	return dotMethodCall{call: call, methodName: methodName, enclosingMethod: enclosing, returnType: returnType}, true
}

// arguments returns the argument expressions of a method call.
func arguments(call antlr.ParserRuleContext) []antlr.ParserRuleContext {
	for _, child := range call.GetChildren() {
		list, ok := child.(*parser.ExpressionListContext)
		if !ok {
			continue
		}
		var args []antlr.ParserRuleContext
		for _, item := range list.GetChildren() {
			if rule, ok := asRule(item); ok {
				args = append(args, rule)
			}
		}
		return args
	}
	return nil
}

// expressionType returns the type of the text of an expression: that of a
// literal, or the type the registry resolves.
func expressionType(text, enclosingMethod string, registry *apextype.Registry) (apextype.Type, bool) {
	if text != "" && text[0] >= '0' && text[0] <= '9' {
		last := text[len(text)-1]
		if last == 'L' || last == 'l' {
			return apextype.Long, true
		}
		if strings.Contains(text, ".") {
			return apextype.Double, true
		}
		return apextype.Integer, true
	}
	if strings.HasPrefix(text, "'") {
		return apextype.String, true
	}
	lower := strings.ToLower(text)
	if lower == "true" || lower == "false" {
		return apextype.Boolean, true
	}
	resolved, ok := registry.ResolveExpression(enclosingMethod, text)
	if !ok {
		return "", false
	}
	return resolved.Type, true
}
