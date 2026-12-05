package mutator

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
	"github.com/octoberswimmer/apexfmt/parser"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// ExperimentalSwitchMutator removes the "when else" clause of a switch
// statement, replaces its block with the block of the first other clause,
// and exchanges the values of adjacent clauses.
type ExperimentalSwitchMutator struct{ base }

func NewExperimentalSwitchMutator() *ExperimentalSwitchMutator {
	return &ExperimentalSwitchMutator{newBase("ExperimentalSwitchMutator", nil)}
}

func isElseClause(when antlr.ParserRuleContext) bool {
	if when.GetChildCount() < 2 {
		return false
	}
	value, ok := when.GetChild(1).(*parser.WhenValueContext)
	return ok && value.ELSE() != nil
}

func (m *ExperimentalSwitchMutator) EnterSwitchStatement(ctx *parser.SwitchStatementContext) {
	var clauses []antlr.ParserRuleContext
	for _, clause := range ctx.AllWhenControl() {
		clauses = append(clauses, clause)
	}
	if len(clauses) == 0 {
		return
	}
	var elseClause, firstOther antlr.ParserRuleContext
	var others []antlr.ParserRuleContext
	for _, clause := range clauses {
		if isElseClause(clause) {
			if elseClause == nil {
				elseClause = clause
			}
			continue
		}
		if firstOther == nil {
			firstOther = clause
		}
		others = append(others, clause)
	}
	if elseClause != nil {
		m.createFromRule(elseClause, "")
		if firstOther != nil && firstOther.GetChildCount() > 2 && elseClause.GetChildCount() > 2 {
			firstBlock, firstOK := asRule(firstOther.GetChild(2))
			elseBlock, elseOK := asRule(elseClause.GetChild(2))
			// The replacement is the text of the block without
			// whitespace, which does not compile when two words of the
			// block were separated only by whitespace.
			if firstOK && elseOK && firstBlock.GetText() != "" {
				m.createFromRule(elseBlock, firstBlock.GetText())
			}
		}
	}
	for index := 0; index+1 < len(others); index++ {
		current, next := others[index], others[index+1]
		if current.GetChildCount() < 3 || next.GetChildCount() < 3 {
			continue
		}
		original := current.GetText() + next.GetText()
		swapped := "when " + textOf(next.GetChild(1)) + " " + textOf(current.GetChild(2)) + "when " + textOf(current.GetChild(1)) + " " + textOf(next.GetChild(2))
		if current.GetStart() != nil && next.GetStop() != nil && m.isSpanCovered(current.GetStart().GetLine(), next.GetStop().GetLine()) {
			m.create(current.GetStart(), next.GetStop(), original, swapped)
		}
	}
}

// isSpanCovered reports whether a line between the two clauses is covered.
// The listener checks only the line the switch statement starts on.
func (m *ExperimentalSwitchMutator) isSpanCovered(startLine, endLine int) bool {
	if m.coveredLines == nil {
		return true
	}
	for line := startLine; line <= endLine; line++ {
		if m.coveredLines[line] {
			return true
		}
	}
	return false
}

// SwitchMutator empties the block of each clause of a switch statement.
type SwitchMutator struct{ base }

func NewSwitchMutator() *SwitchMutator {
	return &SwitchMutator{newBase("SwitchMutator", nil)}
}

func (m *SwitchMutator) EnterWhenControl(ctx antlr.ParserRuleContext) {
	if ctx.GetChildCount() != 3 {
		return
	}
	keyword, ok := asTerminal(ctx.GetChild(0))
	if !ok || strings.ToLower(keyword.GetText()) != "when" {
		return
	}
	if block, ok := asRule(ctx.GetChild(2)); ok {
		m.createFromRule(block, "{}")
	}
}

// MemberVariableMutator removes the initializer of a field.
type MemberVariableMutator struct{ base }

func NewMemberVariableMutator() *MemberVariableMutator {
	return &MemberVariableMutator{newBase("MemberVariableMutator", nil)}
}

func (m *MemberVariableMutator) EnterFieldDeclaration(ctx antlr.ParserRuleContext) {
	for _, child := range ctx.GetChildren() {
		declarators, ok := asRule(child)
		if !ok {
			continue
		}
		for _, item := range declarators.GetChildren() {
			if declarator, ok := asRule(item); ok {
				m.processDeclarator(declarator)
			}
		}
	}
}

func (m *MemberVariableMutator) processDeclarator(declarator antlr.ParserRuleContext) {
	children := declarator.GetChildren()
	if len(children) < 3 {
		return
	}
	equals := -1
	for index, child := range children {
		if textOf(child) == "=" {
			equals = index
			break
		}
	}
	if equals == -1 {
		return
	}
	if equals+1 < len(children) && strings.ToLower(textOf(children[equals+1])) == "null" {
		return
	}
	m.createFromRule(declarator, textOf(children[0]))
}

// RemoveConditionalsMutator replaces the condition of an if statement with
// true and with false.
type RemoveConditionalsMutator struct{ base }

func NewRemoveConditionalsMutator() *RemoveConditionalsMutator {
	return &RemoveConditionalsMutator{newBase("RemoveConditionalsMutator", nil)}
}

func (m *RemoveConditionalsMutator) EnterIfStatement(ctx antlr.ParserRuleContext) {
	if ctx.GetChildCount() < 3 {
		return
	}
	keyword, ok := asTerminal(ctx.GetChild(0))
	if !ok || strings.ToLower(keyword.GetText()) != "if" {
		return
	}
	condition, ok := asRule(ctx.GetChild(1))
	if !ok {
		return
	}
	text := strings.ToLower(condition.GetText())
	if text != "(true)" {
		m.createFromRule(condition, "(true)")
	}
	if text != "(false)" {
		m.createFromRule(condition, "(false)")
	}
}

// UnaryOperatorInsertionMutator replaces a variable with x++, ++x, x-- and
// --x.
type UnaryOperatorInsertionMutator struct{ base }

func NewUnaryOperatorInsertionMutator(registry *apextype.Registry) *UnaryOperatorInsertionMutator {
	return &UnaryOperatorInsertionMutator{newBase("UnaryOperatorInsertionMutator", registry)}
}

func (m *UnaryOperatorInsertionMutator) EnterPrimaryExpression(ctx antlr.ParserRuleContext) {
	// The receiver of a member access or of an index is not a variable
	// the operators can be applied to.
	switch parent := ctx.GetParent().(type) {
	case *parser.DotExpressionContext:
		return
	case *parser.ArrayExpressionContext:
		if first := parent.Expression(0); first != nil && antlr.Tree(first) == antlr.Tree(ctx) {
			return
		}
	}
	if ctx.GetChildCount() != 1 {
		return
	}
	primary, ok := ctx.GetChild(0).(*parser.IdPrimaryContext)
	if !ok {
		return
	}
	text := primary.GetText()
	if m.registry != nil {
		if method, ok := enclosingMethodName(ctx); ok && !m.registry.IsNumericOperand(method, text) {
			return
		}
	}
	if ctx.GetStart() == nil || ctx.GetStop() == nil {
		return
	}
	// A post-increment in a return statement does not change the value
	// returned.
	inReturn := isInsideReturnStatement(ctx)
	if !inReturn {
		m.create(ctx.GetStart(), ctx.GetStop(), text, text+"++")
	}
	m.create(ctx.GetStart(), ctx.GetStop(), text, "++"+text)
	if !inReturn {
		m.create(ctx.GetStart(), ctx.GetStop(), text, text+"--")
	}
	m.create(ctx.GetStart(), ctx.GetStop(), text, "--"+text)
}
