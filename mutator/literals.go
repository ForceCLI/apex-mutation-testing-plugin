package mutator

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/antlr4-go/antlr/v4"
	"github.com/octoberswimmer/apexfmt/parser"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// InlineConstantMutator replaces a literal with other values of its type.
type InlineConstantMutator struct{ base }

func NewInlineConstantMutator(registry *apextype.Registry) *InlineConstantMutator {
	return &InlineConstantMutator{newBase("InlineConstantMutator", registry)}
}

func (m *InlineConstantMutator) EnterLiteral(ctx *parser.LiteralContext) {
	var node antlr.TerminalNode
	var replacements []string
	switch {
	case ctx.IntegerLiteral() != nil:
		node = ctx.IntegerLiteral()
		for _, candidate := range numericCandidates(parseDecimalPrefix(node.GetText())) {
			replacements = append(replacements, formatNumber(candidate))
		}
	case ctx.LongLiteral() != nil:
		node = ctx.LongLiteral()
		digits := node.GetText()
		if strings.HasSuffix(digits, "l") || strings.HasSuffix(digits, "L") {
			digits = digits[:len(digits)-1]
		}
		for _, candidate := range numericCandidates(parseDecimalPrefix(digits)) {
			replacements = append(replacements, formatNumber(candidate)+"L")
		}
	case ctx.NumberLiteral() != nil:
		node = ctx.NumberLiteral()
		for _, candidate := range numericCandidates(parseDecimalPrefix(node.GetText())) {
			text := formatNumber(candidate)
			if !strings.Contains(text, ".") {
				text += ".0"
			}
			replacements = append(replacements, text)
		}
	case ctx.StringLiteral() != nil:
		node = ctx.StringLiteral()
		if node.GetText() != "''" {
			replacements = []string{"''"}
		}
	case ctx.BooleanLiteral() != nil:
		node = ctx.BooleanLiteral()
		if strings.ToLower(node.GetText()) == "true" {
			replacements = []string{"false"}
		} else {
			replacements = []string{"true"}
		}
	case ctx.NULL() != nil:
		node = ctx.NULL()
		if replacement, ok := m.nullReplacement(ctx); ok {
			replacements = []string{replacement}
		}
	default:
		return
	}
	for _, replacement := range replacements {
		m.createFromTerminal(node, replacement)
	}
}

// nullReplacement returns the default value of the type a null literal is
// returned as or assigned to in a declaration.
func (m *InlineConstantMutator) nullReplacement(ctx antlr.Tree) (string, bool) {
	if m.registry == nil {
		return "", false
	}
	for current := ctx.GetParent(); current != nil; current = current.GetParent() {
		switch node := current.(type) {
		case *parser.ReturnStatementContext:
			method, ok := enclosingMethodName(node)
			if !ok {
				return "", false
			}
			resolved, ok := m.registry.ResolveReturn(method)
			if !ok {
				return "", false
			}
			return nonEmptyDefault(resolved.Type, resolved.TypeName)
		case *parser.LocalVariableDeclarationContext:
			return defaultOfTypeRef(node.TypeRef())
		case *parser.FieldDeclarationContext:
			return defaultOfTypeRef(node.TypeRef())
		}
	}
	return "", false
}

func defaultOfTypeRef(typeRef parser.ITypeRefContext) (string, bool) {
	if typeRef == nil {
		return "", false
	}
	typeName := typeRef.GetText()
	if typeName == "" {
		return "", false
	}
	return nonEmptyDefault(apextype.Classify(typeName, nil), typeName)
}

func nonEmptyDefault(apexType apextype.Type, typeName string) (string, bool) {
	value, ok := apextype.DefaultValue(apexType, typeName)
	return value, ok && value != ""
}

// numericCandidates returns 0, 1, -1, value+1 and value-1 without
// repetitions and without value, in that order.
func numericCandidates(value float64) []float64 {
	var candidates []float64
	for _, candidate := range []float64{0, 1, -1, value + 1, value - 1} {
		if candidate == value {
			continue
		}
		seen := false
		for _, existing := range candidates {
			if existing == candidate || (math.IsNaN(existing) && math.IsNaN(candidate)) {
				seen = true
				break
			}
		}
		if !seen {
			candidates = append(candidates, candidate)
		}
	}
	return candidates
}

var decimalPrefix = regexp.MustCompile(`^[+-]?(\d+\.?\d*([eE][+-]?\d+)?|\.\d+([eE][+-]?\d+)?)`)

// parseDecimalPrefix reads the number at the start of text as a 64-bit
// float, as JavaScript's parseFloat does.  Upstream computes the
// replacements of integer and long literals in 64-bit floats as well, so a
// literal above 2^53 gets rounded neighbours.
func parseDecimalPrefix(text string) float64 {
	match := decimalPrefix.FindString(text)
	if match == "" {
		return math.NaN()
	}
	value, err := strconv.ParseFloat(match, 64)
	if err != nil && !math.IsInf(value, 0) {
		return math.NaN()
	}
	return value
}

// formatNumber writes a 64-bit float as JavaScript's String does.
func formatNumber(value float64) string {
	switch {
	case math.IsNaN(value):
		return "NaN"
	case math.IsInf(value, 1):
		return "Infinity"
	case math.IsInf(value, -1):
		return "-Infinity"
	case value == 0:
		return "0"
	}
	magnitude := math.Abs(value)
	if magnitude >= 1e21 || magnitude < 1e-6 {
		text := strconv.FormatFloat(value, 'e', -1, 64)
		mantissa, exponent, _ := strings.Cut(text, "e")
		sign := exponent[:1]
		digits := strings.TrimLeft(exponent[1:], "0")
		if sign == "+" {
			return mantissa + "e+" + digits
		}
		return mantissa + "e-" + digits
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}
