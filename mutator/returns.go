package mutator

import (
	"regexp"
	"strings"

	"github.com/antlr4-go/antlr/v4"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// returnMutator replaces the expression of a return statement with a
// fixed value in the methods whose return type is eligible.
type returnMutator struct {
	base
	value    string
	eligible func(apextype.Type) bool
}

func (m *returnMutator) EnterReturnStatement(ctx antlr.ParserRuleContext) {
	if m.registry == nil {
		return
	}
	method, ok := enclosingMethodName(ctx)
	if !ok {
		return
	}
	resolved, ok := m.registry.ResolveReturn(method)
	if !ok || !m.eligible(resolved.Type) {
		return
	}
	if ctx.GetChildCount() < 2 {
		return
	}
	expression, ok := asRule(ctx.GetChild(1))
	if !ok {
		return
	}
	if strings.ToLower(strings.TrimSpace(expression.GetText())) == m.value {
		return
	}
	m.createFromRule(expression, m.value)
}

// FalseReturnMutator replaces the value a Boolean method returns with
// false.
type FalseReturnMutator struct{ returnMutator }

func NewFalseReturnMutator(registry *apextype.Registry) *FalseReturnMutator {
	return &FalseReturnMutator{returnMutator{base: newBase("FalseReturnMutator", registry), value: "false", eligible: isBoolean}}
}

// TrueReturnMutator replaces the value a Boolean method returns with true.
type TrueReturnMutator struct{ returnMutator }

func NewTrueReturnMutator(registry *apextype.Registry) *TrueReturnMutator {
	return &TrueReturnMutator{returnMutator{base: newBase("TrueReturnMutator", registry), value: "true", eligible: isBoolean}}
}

// NullReturnMutator replaces the value a method returns with null.
type NullReturnMutator struct{ returnMutator }

func NewNullReturnMutator(registry *apextype.Registry) *NullReturnMutator {
	return &NullReturnMutator{returnMutator{base: newBase("NullReturnMutator", registry), value: "null", eligible: func(apexType apextype.Type) bool {
		return apexType != apextype.Void
	}}}
}

func isBoolean(apexType apextype.Type) bool { return apexType == apextype.Boolean }

// EmptyReturnMutator replaces the value a method returns with the empty
// value of its return type.
type EmptyReturnMutator struct{ base }

func NewEmptyReturnMutator(registry *apextype.Registry) *EmptyReturnMutator {
	return &EmptyReturnMutator{newBase("EmptyReturnMutator", registry)}
}

var emptyReturnSkippedTypes = map[apextype.Type]bool{
	apextype.Void:      true,
	apextype.Boolean:   true,
	apextype.SObject:   true,
	apextype.Object:    true,
	apextype.ApexClass: true,
	apextype.Date:      true,
	apextype.DateTime:  true,
	apextype.Time:      true,
}

func (m *EmptyReturnMutator) EnterReturnStatement(ctx antlr.ParserRuleContext) {
	if m.registry == nil {
		return
	}
	method, ok := enclosingMethodName(ctx)
	if !ok {
		return
	}
	resolved, ok := m.registry.ResolveReturn(method)
	if !ok || emptyReturnSkippedTypes[resolved.Type] {
		return
	}
	if ctx.GetChildCount() < 2 {
		return
	}
	expression, ok := asRule(ctx.GetChild(1))
	if !ok {
		return
	}
	if IsEmptyValue(resolved.TypeName, expression.GetText()) {
		return
	}
	if empty, ok := apextype.DefaultValue(resolved.Type, resolved.TypeName); ok && empty != "" {
		m.createFromRule(expression, empty)
	}
}

// The text of a node has no whitespace, so the collection patterns, which
// require whitespace after "new", do not match the text of a parsed
// expression.  They are kept as upstream has them.
var (
	emptyListPattern  = regexp.MustCompile(`(?i)new\s+List<[^>]*>\s*\(\s*\)`)
	emptyArrayPattern = regexp.MustCompile(`new\s+[^\[\]]+\[\s*\]\s*\{\s*\}`)
	emptySetPattern   = regexp.MustCompile(`(?i)new\s+Set<[^>]*>\s*\(\s*\)`)
	emptyMapPattern   = regexp.MustCompile(`(?i)new\s+Map<[^>]*>\s*\(\s*\)`)
	zeroDecimal       = regexp.MustCompile(`^0\.0+$`)
)

// IsEmptyValue reports whether the text of an expression is already the
// empty value of a type.
func IsEmptyValue(typeName, expression string) bool {
	lower := strings.ToLower(typeName)
	if strings.HasPrefix(lower, "list<") || strings.HasSuffix(lower, "[]") {
		return emptyListPattern.MatchString(expression) || emptyArrayPattern.MatchString(expression)
	}
	if strings.HasPrefix(lower, "set<") {
		return emptySetPattern.MatchString(expression)
	}
	if strings.HasPrefix(lower, "map<") {
		return emptyMapPattern.MatchString(expression)
	}
	if expression == "null" {
		return true
	}
	switch lower {
	case "string":
		return expression == "''"
	case "integer":
		return expression == "0"
	case "double", "decimal":
		return expression == "0" || zeroDecimal.MatchString(expression)
	case "long":
		return expression == "0" || expression == "0L"
	}
	return false
}

// NegationMutator replaces the value a numeric method returns with its
// negation.
type NegationMutator struct{ base }

func NewNegationMutator(registry *apextype.Registry) *NegationMutator {
	return &NegationMutator{newBase("NegationMutator", registry)}
}

var zeroLiteral = regexp.MustCompile(`^0+(\.0+)?[lLdD]?$`)

func (m *NegationMutator) EnterReturnStatement(ctx antlr.ParserRuleContext) {
	if m.registry == nil {
		return
	}
	method, ok := enclosingMethodName(ctx)
	if !ok || !m.registry.IsNumericReturn(method) {
		return
	}
	if ctx.GetChildCount() < 2 {
		return
	}
	expression, ok := asRule(ctx.GetChild(1))
	if !ok {
		return
	}
	if expression.GetChildCount() == 2 {
		if first, ok := asTerminal(expression.GetChild(0)); ok && first.GetText() == "-" {
			return
		}
	}
	text := expression.GetText()
	if zeroLiteral.MatchString(text) {
		return
	}
	if expression.GetChildCount() > 1 {
		m.createFromRule(expression, "-("+text+")")
		return
	}
	m.createFromRule(expression, "-"+text)
}
