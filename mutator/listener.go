package mutator

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
	"github.com/octoberswimmer/apexfmt/parser"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// SkipPattern reports whether a source line is excluded from mutation.
type SkipPattern interface {
	MatchString(line string) bool
}

// Entry is a mutator of the registry.
type Entry struct {
	// Name is the name a mutator is included or excluded by, such as
	// "ArithmeticOperator".
	Name string
	New  func(registry *apextype.Registry) Mutator
}

// Registry lists the mutators in the order their hooks run on one node.
var Registry = []Entry{
	{"ArgumentPropagation", func(r *apextype.Registry) Mutator { return NewArgumentPropagationMutator(r) }},
	{"ArithmeticOperator", func(r *apextype.Registry) Mutator { return NewArithmeticOperatorMutator(r) }},
	{"ArithmeticOperatorDeletion", func(r *apextype.Registry) Mutator { return NewArithmeticOperatorDeletionMutator(r) }},
	{"BitwiseOperator", func(*apextype.Registry) Mutator { return NewBitwiseOperatorMutator() }},
	{"BoundaryCondition", func(*apextype.Registry) Mutator { return NewBoundaryConditionMutator() }},
	{"ConstructorCall", func(*apextype.Registry) Mutator { return NewConstructorCallMutator() }},
	{"EmptyReturn", func(r *apextype.Registry) Mutator { return NewEmptyReturnMutator(r) }},
	{"EqualityCondition", func(*apextype.Registry) Mutator { return NewEqualityConditionMutator() }},
	{"ExperimentalSwitch", func(*apextype.Registry) Mutator { return NewExperimentalSwitchMutator() }},
	{"FalseReturn", func(r *apextype.Registry) Mutator { return NewFalseReturnMutator(r) }},
	{"Increment", func(*apextype.Registry) Mutator { return NewIncrementMutator() }},
	{"InlineConstant", func(r *apextype.Registry) Mutator { return NewInlineConstantMutator(r) }},
	{"InvertNegatives", func(*apextype.Registry) Mutator { return NewInvertNegativesMutator() }},
	{"LogicalOperator", func(*apextype.Registry) Mutator { return NewLogicalOperatorMutator() }},
	{"LogicalOperatorDeletion", func(*apextype.Registry) Mutator { return NewLogicalOperatorDeletionMutator() }},
	{"MemberVariable", func(*apextype.Registry) Mutator { return NewMemberVariableMutator() }},
	{"NakedReceiver", func(r *apextype.Registry) Mutator { return NewNakedReceiverMutator(r) }},
	{"Negation", func(r *apextype.Registry) Mutator { return NewNegationMutator(r) }},
	{"NonVoidMethodCall", func(r *apextype.Registry) Mutator { return NewNonVoidMethodCallMutator(r) }},
	{"NullReturn", func(r *apextype.Registry) Mutator { return NewNullReturnMutator(r) }},
	{"RemoveConditionals", func(*apextype.Registry) Mutator { return NewRemoveConditionalsMutator() }},
	{"RemoveIncrements", func(*apextype.Registry) Mutator { return NewRemoveIncrementsMutator() }},
	{"Switch", func(*apextype.Registry) Mutator { return NewSwitchMutator() }},
	{"TrueReturn", func(r *apextype.Registry) Mutator { return NewTrueReturnMutator(r) }},
	{"UnaryOperatorInsertion", func(r *apextype.Registry) Mutator { return NewUnaryOperatorInsertionMutator(r) }},
	{"VoidMethodCall", func(*apextype.Registry) Mutator { return NewVoidMethodCallMutator() }},
}

// Listener passes each node of a tree walk to the mutators that have a
// hook for its rule, when the line the node starts on is eligible.
// Mutations are recorded in the order of the walk, and for one node in the
// order of the mutators.
type Listener struct {
	*parser.BaseApexParserListener
	mutators     []Mutator
	mutations    []*Mutation
	coveredLines map[int]bool
	skipPatterns []SkipPattern
	// allowedLines is nil when every covered line is allowed.
	allowedLines map[int]bool
	sourceLines  []string
}

// NewListener returns a listener over the mutators.  A line is eligible
// when it is covered, is in allowedLines when that is not nil, and matches
// no skip pattern.
func NewListener(mutators []Mutator, coveredLines map[int]bool, skipPatterns []SkipPattern, allowedLines map[int]bool, source string) *Listener {
	listener := &Listener{
		BaseApexParserListener: &parser.BaseApexParserListener{},
		mutators:               mutators,
		coveredLines:           coveredLines,
		skipPatterns:           skipPatterns,
		allowedLines:           allowedLines,
	}
	if source != "" {
		listener.sourceLines = strings.Split(source, "\n")
	}
	for _, mutator := range mutators {
		mutator.attach(&listener.mutations, coveredLines)
	}
	return listener
}

// Mutations returns the mutations recorded so far.
func (l *Listener) Mutations() []*Mutation { return l.mutations }

// Walk walks a parse tree and returns the mutations.
func (l *Listener) Walk(tree antlr.ParseTree) []*Mutation {
	antlr.ParseTreeWalkerDefault.Walk(l, tree)
	return l.mutations
}

func (l *Listener) eligible(ctx antlr.ParserRuleContext) bool {
	start := ctx.GetStart()
	if start == nil {
		return false
	}
	line := start.GetLine()
	if line == 0 || !l.coveredLines[line] {
		return false
	}
	if l.allowedLines != nil && !l.allowedLines[line] {
		return false
	}
	if len(l.skipPatterns) > 0 && len(l.sourceLines) >= line {
		sourceLine := l.sourceLines[line-1]
		for _, pattern := range l.skipPatterns {
			if pattern.MatchString(sourceLine) {
				return false
			}
		}
	}
	return true
}

// dispatch calls hook for each mutator that implements H.
func dispatch[H any](l *Listener, ctx antlr.ParserRuleContext, hook func(H)) {
	if !l.eligible(ctx) {
		return
	}
	for _, mutator := range l.mutators {
		if implementation, ok := mutator.(H); ok {
			hook(implementation)
		}
	}
}

type ruleHook = antlr.ParserRuleContext

func (l *Listener) EnterMethodCallExpression(ctx *parser.MethodCallExpressionContext) {
	dispatch(l, ctx, func(h interface{ EnterMethodCallExpression(ruleHook) }) { h.EnterMethodCallExpression(ctx) })
}

func (l *Listener) EnterDotExpression(ctx *parser.DotExpressionContext) {
	dispatch(l, ctx, func(h interface{ EnterDotExpression(ruleHook) }) { h.EnterDotExpression(ctx) })
}

func (l *Listener) EnterArth1Expression(ctx *parser.Arth1ExpressionContext) {
	dispatch(l, ctx, func(h interface{ EnterArth1Expression(ruleHook) }) { h.EnterArth1Expression(ctx) })
}

func (l *Listener) EnterArth2Expression(ctx *parser.Arth2ExpressionContext) {
	dispatch(l, ctx, func(h interface{ EnterArth2Expression(ruleHook) }) { h.EnterArth2Expression(ctx) })
}

func (l *Listener) EnterBitAndExpression(ctx *parser.BitAndExpressionContext) {
	dispatch(l, ctx, func(h interface{ EnterBitAndExpression(ruleHook) }) { h.EnterBitAndExpression(ctx) })
}

func (l *Listener) EnterBitOrExpression(ctx *parser.BitOrExpressionContext) {
	dispatch(l, ctx, func(h interface{ EnterBitOrExpression(ruleHook) }) { h.EnterBitOrExpression(ctx) })
}

func (l *Listener) EnterBitNotExpression(ctx *parser.BitNotExpressionContext) {
	dispatch(l, ctx, func(h interface{ EnterBitNotExpression(ruleHook) }) { h.EnterBitNotExpression(ctx) })
}

func (l *Listener) EnterCmpExpression(ctx *parser.CmpExpressionContext) {
	dispatch(l, ctx, func(h interface{ EnterCmpExpression(ruleHook) }) { h.EnterCmpExpression(ctx) })
}

func (l *Listener) EnterNewInstanceExpression(ctx *parser.NewInstanceExpressionContext) {
	dispatch(l, ctx, func(h interface{ EnterNewInstanceExpression(ruleHook) }) { h.EnterNewInstanceExpression(ctx) })
}

func (l *Listener) EnterReturnStatement(ctx *parser.ReturnStatementContext) {
	dispatch(l, ctx, func(h interface{ EnterReturnStatement(ruleHook) }) { h.EnterReturnStatement(ctx) })
}

func (l *Listener) EnterEqualityExpression(ctx *parser.EqualityExpressionContext) {
	dispatch(l, ctx, func(h interface{ EnterEqualityExpression(ruleHook) }) { h.EnterEqualityExpression(ctx) })
}

func (l *Listener) EnterSwitchStatement(ctx *parser.SwitchStatementContext) {
	dispatch(l, ctx, func(h interface {
		EnterSwitchStatement(*parser.SwitchStatementContext)
	}) {
		h.EnterSwitchStatement(ctx)
	})
}

func (l *Listener) EnterPostOpExpression(ctx *parser.PostOpExpressionContext) {
	dispatch(l, ctx, func(h interface{ EnterPostOpExpression(ruleHook) }) { h.EnterPostOpExpression(ctx) })
}

func (l *Listener) EnterPreOpExpression(ctx *parser.PreOpExpressionContext) {
	dispatch(l, ctx, func(h interface{ EnterPreOpExpression(ruleHook) }) { h.EnterPreOpExpression(ctx) })
}

func (l *Listener) EnterLiteral(ctx *parser.LiteralContext) {
	dispatch(l, ctx, func(h interface{ EnterLiteral(*parser.LiteralContext) }) { h.EnterLiteral(ctx) })
}

func (l *Listener) EnterLogAndExpression(ctx *parser.LogAndExpressionContext) {
	dispatch(l, ctx, func(h interface{ EnterLogAndExpression(ruleHook) }) { h.EnterLogAndExpression(ctx) })
}

func (l *Listener) EnterLogOrExpression(ctx *parser.LogOrExpressionContext) {
	dispatch(l, ctx, func(h interface{ EnterLogOrExpression(ruleHook) }) { h.EnterLogOrExpression(ctx) })
}

func (l *Listener) EnterFieldDeclaration(ctx *parser.FieldDeclarationContext) {
	dispatch(l, ctx, func(h interface{ EnterFieldDeclaration(ruleHook) }) { h.EnterFieldDeclaration(ctx) })
}

func (l *Listener) EnterLocalVariableDeclarationStatement(ctx *parser.LocalVariableDeclarationStatementContext) {
	dispatch(l, ctx, func(h interface{ EnterLocalVariableDeclarationStatement(ruleHook) }) {
		h.EnterLocalVariableDeclarationStatement(ctx)
	})
}

func (l *Listener) EnterAssignExpression(ctx *parser.AssignExpressionContext) {
	dispatch(l, ctx, func(h interface{ EnterAssignExpression(ruleHook) }) { h.EnterAssignExpression(ctx) })
}

func (l *Listener) EnterIfStatement(ctx *parser.IfStatementContext) {
	dispatch(l, ctx, func(h interface{ EnterIfStatement(ruleHook) }) { h.EnterIfStatement(ctx) })
}

func (l *Listener) EnterWhenControl(ctx *parser.WhenControlContext) {
	dispatch(l, ctx, func(h interface{ EnterWhenControl(ruleHook) }) { h.EnterWhenControl(ctx) })
}

func (l *Listener) EnterPrimaryExpression(ctx *parser.PrimaryExpressionContext) {
	dispatch(l, ctx, func(h interface{ EnterPrimaryExpression(ruleHook) }) { h.EnterPrimaryExpression(ctx) })
}

func (l *Listener) EnterExpressionStatement(ctx *parser.ExpressionStatementContext) {
	dispatch(l, ctx, func(h interface{ EnterExpressionStatement(ruleHook) }) { h.EnterExpressionStatement(ctx) })
}
