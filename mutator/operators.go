package mutator

import (
	"regexp"
	"strings"

	"github.com/antlr4-go/antlr/v4"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// ArithmeticOperatorMutator replaces +, -, * and / with each of the other
// three.
type ArithmeticOperatorMutator struct{ base }

func NewArithmeticOperatorMutator(registry *apextype.Registry) *ArithmeticOperatorMutator {
	return &ArithmeticOperatorMutator{newBase("ArithmeticOperatorMutator", registry)}
}

var arithmeticReplacements = map[string][]string{
	"+": {"-", "*", "/"},
	"-": {"+", "*", "/"},
	"*": {"+", "-", "/"},
	"/": {"+", "-", "*"},
}

func (m *ArithmeticOperatorMutator) EnterArth1Expression(ctx antlr.ParserRuleContext) { m.process(ctx) }
func (m *ArithmeticOperatorMutator) EnterArth2Expression(ctx antlr.ParserRuleContext) { m.process(ctx) }

func (m *ArithmeticOperatorMutator) process(ctx antlr.ParserRuleContext) {
	if ctx.GetChildCount() != 3 {
		return
	}
	operator, ok := asTerminal(ctx.GetChild(1))
	if !ok {
		return
	}
	replacements, ok := arithmeticReplacements[operator.GetText()]
	if !ok {
		return
	}
	if operator.GetText() == "+" && m.isNonNumericContext(ctx) {
		return
	}
	for _, replacement := range replacements {
		m.createFromTerminal(operator, replacement)
	}
}

// ArithmeticOperatorDeletionMutator replaces an arithmetic expression with
// its left operand and with its right operand.
type ArithmeticOperatorDeletionMutator struct{ base }

func NewArithmeticOperatorDeletionMutator(registry *apextype.Registry) *ArithmeticOperatorDeletionMutator {
	return &ArithmeticOperatorDeletionMutator{newBase("ArithmeticOperatorDeletionMutator", registry)}
}

var (
	literalZero = regexp.MustCompile(`^0[lL]?$|^0\.0+[dDfF]?$`)
	literalOne  = regexp.MustCompile(`^1[lL]?$|^1\.0+[dDfF]?$`)
)

func (m *ArithmeticOperatorDeletionMutator) EnterArth1Expression(ctx antlr.ParserRuleContext) {
	m.process(ctx)
}

func (m *ArithmeticOperatorDeletionMutator) EnterArth2Expression(ctx antlr.ParserRuleContext) {
	m.process(ctx)
}

func (m *ArithmeticOperatorDeletionMutator) process(ctx antlr.ParserRuleContext) {
	if ctx.GetChildCount() != 3 {
		return
	}
	operatorNode, ok := asTerminal(ctx.GetChild(1))
	if !ok {
		return
	}
	operator := operatorNode.GetText()
	if operator != "+" && operator != "-" && operator != "*" && operator != "/" {
		return
	}
	if operator == "+" && m.isNonNumericContext(ctx) {
		return
	}
	if ctx.GetStart() == nil || ctx.GetStop() == nil {
		return
	}
	left := textOf(ctx.GetChild(0))
	right := textOf(ctx.GetChild(2))
	// Removing an operand that is the identity of the operator leaves an
	// equivalent expression, so that replacement is not generated.
	rightIsIdentity := literalOne.MatchString(right)
	if operator == "+" || operator == "-" {
		rightIsIdentity = literalZero.MatchString(right)
	}
	if !rightIsIdentity {
		m.create(ctx.GetStart(), ctx.GetStop(), ctx.GetText(), left)
	}
	leftIsIdentity := false
	switch operator {
	case "+":
		leftIsIdentity = literalZero.MatchString(left)
	case "*":
		leftIsIdentity = literalOne.MatchString(left)
	}
	if !leftIsIdentity {
		m.create(ctx.GetStart(), ctx.GetStop(), ctx.GetText(), right)
	}
}

// BitwiseOperatorMutator replaces & with |, | with & and ^ with &.
type BitwiseOperatorMutator struct{ base }

func NewBitwiseOperatorMutator() *BitwiseOperatorMutator {
	return &BitwiseOperatorMutator{newBase("BitwiseOperatorMutator", nil)}
}

var bitwiseReplacements = map[string]string{"&": "|", "|": "&", "^": "&"}

func (m *BitwiseOperatorMutator) EnterBitAndExpression(ctx antlr.ParserRuleContext) { m.process(ctx) }
func (m *BitwiseOperatorMutator) EnterBitOrExpression(ctx antlr.ParserRuleContext)  { m.process(ctx) }
func (m *BitwiseOperatorMutator) EnterBitNotExpression(ctx antlr.ParserRuleContext) { m.process(ctx) }

func (m *BitwiseOperatorMutator) process(ctx antlr.ParserRuleContext) {
	replaceMiddleOperator(&m.base, ctx, bitwiseReplacements)
}

// replaceMiddleOperator replaces the operator of a binary expression with
// its entry in replacements.
func replaceMiddleOperator(b *base, ctx antlr.ParserRuleContext, replacements map[string]string) {
	if ctx.GetChildCount() != 3 {
		return
	}
	operator, ok := asTerminal(ctx.GetChild(1))
	if !ok {
		return
	}
	if replacement, ok := replacements[operator.GetText()]; ok {
		b.createFromTerminal(operator, replacement)
	}
}

// BoundaryConditionMutator replaces < with <=, <= with <, > with >= and
// >= with >.
type BoundaryConditionMutator struct{ base }

func NewBoundaryConditionMutator() *BoundaryConditionMutator {
	return &BoundaryConditionMutator{newBase("BoundaryConditionMutator", nil)}
}

var boundaryReplacements = map[string]string{"<": "<=", "<=": "<", ">": ">=", ">=": ">"}

func (m *BoundaryConditionMutator) EnterCmpExpression(ctx antlr.ParserRuleContext) {
	if ctx.GetChildCount() < 3 {
		return
	}
	// The lexer produces ">=" as the two tokens ">" and "=".
	operator := ""
	var tokens []antlr.Token
	for _, child := range ctx.GetChildren() {
		node, ok := asTerminal(child)
		if !ok {
			continue
		}
		switch node.GetText() {
		case ">", "<", "=", "!":
			operator += node.GetText()
			if node.GetSymbol() != nil {
				tokens = append(tokens, node.GetSymbol())
			}
		}
	}
	replacement, ok := boundaryReplacements[operator]
	if ok && len(tokens) > 0 {
		m.create(tokens[0], tokens[len(tokens)-1], operator, replacement)
	}
}

// EqualityConditionMutator replaces == with !=, != with ==, === with !==
// and !== with ===.
type EqualityConditionMutator struct{ base }

func NewEqualityConditionMutator() *EqualityConditionMutator {
	return &EqualityConditionMutator{newBase("EqualityConditionMutator", nil)}
}

var equalityReplacements = map[string]string{"==": "!=", "!=": "==", "===": "!==", "!==": "==="}

func (m *EqualityConditionMutator) EnterEqualityExpression(ctx antlr.ParserRuleContext) {
	if ctx.GetChildCount() < 3 {
		return
	}
	for _, child := range ctx.GetChildren() {
		node, ok := asTerminal(child)
		if !ok {
			continue
		}
		if replacement, ok := equalityReplacements[node.GetText()]; ok {
			m.createFromTerminal(node, replacement)
		}
	}
}

// IncrementMutator replaces ++ with -- and -- with ++.
type IncrementMutator struct{ base }

func NewIncrementMutator() *IncrementMutator {
	return &IncrementMutator{newBase("IncrementMutator", nil)}
}

var incrementReplacements = map[string]string{"++": "--", "--": "++"}

func (m *IncrementMutator) EnterPostOpExpression(ctx antlr.ParserRuleContext) { m.process(ctx) }
func (m *IncrementMutator) EnterPreOpExpression(ctx antlr.ParserRuleContext)  { m.process(ctx) }

func (m *IncrementMutator) process(ctx antlr.ParserRuleContext) {
	if ctx.GetChildCount() != 2 {
		return
	}
	operator, ok := asTerminal(ctx.GetChild(0))
	if !ok {
		operator, ok = asTerminal(ctx.GetChild(1))
	}
	if !ok {
		return
	}
	if replacement, ok := incrementReplacements[operator.GetText()]; ok {
		m.createFromTerminal(operator, replacement)
	}
}

// RemoveIncrementsMutator replaces x++, x--, ++x and --x with x.
type RemoveIncrementsMutator struct{ base }

func NewRemoveIncrementsMutator() *RemoveIncrementsMutator {
	return &RemoveIncrementsMutator{newBase("RemoveIncrementsMutator", nil)}
}

func (m *RemoveIncrementsMutator) EnterPostOpExpression(ctx antlr.ParserRuleContext) {
	if ctx.GetChildCount() != 2 {
		return
	}
	operator, ok := asTerminal(ctx.GetChild(1))
	if !ok || (operator.GetText() != "++" && operator.GetText() != "--") {
		return
	}
	// The value of "return x++" is that of "return x".
	if isInsideReturnStatement(ctx) {
		return
	}
	m.createFromRule(ctx, textOf(ctx.GetChild(0)))
}

func (m *RemoveIncrementsMutator) EnterPreOpExpression(ctx antlr.ParserRuleContext) {
	if ctx.GetChildCount() != 2 {
		return
	}
	operator, ok := asTerminal(ctx.GetChild(0))
	if !ok || (operator.GetText() != "++" && operator.GetText() != "--") {
		return
	}
	m.createFromRule(ctx, textOf(ctx.GetChild(1)))
}

// InvertNegativesMutator replaces -x with x.
type InvertNegativesMutator struct{ base }

func NewInvertNegativesMutator() *InvertNegativesMutator {
	return &InvertNegativesMutator{newBase("InvertNegativesMutator", nil)}
}

func (m *InvertNegativesMutator) EnterPreOpExpression(ctx antlr.ParserRuleContext) {
	if ctx.GetChildCount() != 2 {
		return
	}
	operator, ok := asTerminal(ctx.GetChild(0))
	if !ok || operator.GetText() != "-" {
		return
	}
	m.createFromRule(ctx, textOf(ctx.GetChild(1)))
}

// LogicalOperatorMutator replaces && with || and || with &&.
type LogicalOperatorMutator struct{ base }

func NewLogicalOperatorMutator() *LogicalOperatorMutator {
	return &LogicalOperatorMutator{newBase("LogicalOperatorMutator", nil)}
}

var logicalReplacements = map[string]string{"&&": "||", "||": "&&"}

func (m *LogicalOperatorMutator) EnterLogAndExpression(ctx antlr.ParserRuleContext) {
	replaceMiddleOperator(&m.base, ctx, logicalReplacements)
}

func (m *LogicalOperatorMutator) EnterLogOrExpression(ctx antlr.ParserRuleContext) {
	replaceMiddleOperator(&m.base, ctx, logicalReplacements)
}

// LogicalOperatorDeletionMutator replaces a && b and a || b with a and
// with b.
type LogicalOperatorDeletionMutator struct{ base }

func NewLogicalOperatorDeletionMutator() *LogicalOperatorDeletionMutator {
	return &LogicalOperatorDeletionMutator{newBase("LogicalOperatorDeletionMutator", nil)}
}

func (m *LogicalOperatorDeletionMutator) EnterLogAndExpression(ctx antlr.ParserRuleContext) {
	m.process(ctx, "true")
}

func (m *LogicalOperatorDeletionMutator) EnterLogOrExpression(ctx antlr.ParserRuleContext) {
	m.process(ctx, "false")
}

// process generates both replacements except the one that removes an
// operand equal to identity, which leaves an equivalent expression.
func (m *LogicalOperatorDeletionMutator) process(ctx antlr.ParserRuleContext, identity string) {
	if ctx.GetChildCount() != 3 {
		return
	}
	if _, ok := asTerminal(ctx.GetChild(1)); !ok {
		return
	}
	if ctx.GetStart() == nil || ctx.GetStop() == nil {
		return
	}
	left := textOf(ctx.GetChild(0))
	right := textOf(ctx.GetChild(2))
	if strings.ToLower(right) != identity {
		m.create(ctx.GetStart(), ctx.GetStop(), ctx.GetText(), left)
	}
	if strings.ToLower(left) != identity {
		m.create(ctx.GetStart(), ctx.GetStop(), ctx.GetText(), right)
	}
}
