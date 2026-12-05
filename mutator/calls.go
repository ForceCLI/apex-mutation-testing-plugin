package mutator

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
	"github.com/octoberswimmer/apexfmt/parser"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// ArgumentPropagationMutator replaces a method call with each argument
// whose type is the return type of the method.
type ArgumentPropagationMutator struct{ base }

func NewArgumentPropagationMutator(registry *apextype.Registry) *ArgumentPropagationMutator {
	return &ArgumentPropagationMutator{newBase("ArgumentPropagationMutator", registry)}
}

func (m *ArgumentPropagationMutator) EnterMethodCallExpression(ctx antlr.ParserRuleContext) {
	if ctx.GetChildCount() != 1 {
		return
	}
	call, ok := asRule(ctx.GetChild(0))
	if !ok || call.GetChildCount() < 3 {
		return
	}
	methodName := textOf(call.GetChild(0))
	enclosing, ok := enclosingMethodName(ctx)
	if m.registry == nil || !ok {
		return
	}
	returnType, ok := m.registry.ResolveExpression(enclosing, methodName+"()")
	if !ok {
		return
	}
	m.createForMatchingArguments(ctx, arguments(call), returnType.Type, enclosing)
}

func (m *ArgumentPropagationMutator) EnterDotExpression(ctx antlr.ParserRuleContext) {
	if m.registry == nil {
		return
	}
	info, ok := resolveDotMethodCall(ctx, m.registry)
	if !ok {
		return
	}
	m.createForMatchingArguments(ctx, arguments(info.call), info.returnType.Type, info.enclosingMethod)
}

func (m *ArgumentPropagationMutator) createForMatchingArguments(ctx antlr.ParserRuleContext, args []antlr.ParserRuleContext, returnType apextype.Type, enclosing string) {
	for _, arg := range args {
		argType, ok := expressionType(arg.GetText(), enclosing, m.registry)
		if ok && argType == returnType {
			m.createFromRule(ctx, arg.GetText())
		}
	}
}

// ConstructorCallMutator replaces "new T(...)" with null, except in a
// throw statement.
type ConstructorCallMutator struct{ base }

func NewConstructorCallMutator() *ConstructorCallMutator {
	return &ConstructorCallMutator{newBase("ConstructorCallMutator", nil)}
}

func (m *ConstructorCallMutator) EnterNewInstanceExpression(ctx antlr.ParserRuleContext) {
	if ctx.GetChildCount() != 2 {
		return
	}
	keyword, ok := asTerminal(ctx.GetChild(0))
	if !ok || strings.ToLower(keyword.GetText()) != "new" {
		return
	}
	if isInsideThrowStatement(ctx) {
		return
	}
	m.createFromRule(ctx, "null")
}

// NakedReceiverMutator replaces "receiver.method(...)" with "receiver"
// when the receiver has the type the method returns.
type NakedReceiverMutator struct{ base }

func NewNakedReceiverMutator(registry *apextype.Registry) *NakedReceiverMutator {
	return &NakedReceiverMutator{newBase("NakedReceiverMutator", registry)}
}

func (m *NakedReceiverMutator) EnterDotExpression(ctx antlr.ParserRuleContext) {
	if m.registry == nil {
		return
	}
	info, ok := resolveDotMethodCall(ctx, m.registry)
	if !ok {
		return
	}
	receiver := textOf(ctx.GetChild(0))
	receiverType, ok := m.registry.ResolveExpression(info.enclosingMethod, receiver)
	if !ok {
		return
	}
	if receiverType.Type == info.returnType.Type {
		m.createFromRule(ctx, receiver)
	}
}

// NonVoidMethodCallMutator replaces a method call whose value is stored in
// a variable with the default value of the type of the variable.
type NonVoidMethodCallMutator struct{ base }

func NewNonVoidMethodCallMutator(registry *apextype.Registry) *NonVoidMethodCallMutator {
	return &NonVoidMethodCallMutator{newBase("NonVoidMethodCallMutator", registry)}
}

func (m *NonVoidMethodCallMutator) EnterLocalVariableDeclarationStatement(ctx antlr.ParserRuleContext) {
	if ctx.GetChildCount() == 0 {
		return
	}
	declaration, ok := asRule(ctx.GetChild(0))
	if !ok || declaration.GetChildCount() < 2 {
		return
	}
	// The type is read from the first child and the declarators from the
	// second, so a declaration with a modifier yields no mutation.
	typeName := textOf(declaration.GetChild(0))
	declarators, ok := asRule(declaration.GetChild(1))
	if !ok {
		return
	}
	for _, child := range declarators.GetChildren() {
		if declarator, ok := asRule(child); ok {
			m.processDeclarator(declarator, typeName)
		}
	}
}

func (m *NonVoidMethodCallMutator) processDeclarator(declarator antlr.ParserRuleContext, typeName string) {
	children := declarator.GetChildren()
	equals := -1
	for index, child := range children {
		if textOf(child) == "=" {
			equals = index
			break
		}
	}
	if equals == -1 || equals+1 >= len(children) {
		return
	}
	initializer, ok := asRule(children[equals+1])
	if !ok {
		return
	}
	if _, isNew := initializer.(*parser.NewInstanceExpressionContext); isNew {
		return
	}
	if !isMethodCall(initializer) {
		return
	}
	m.createFromRule(initializer, defaultValueOfTypeName(typeName))
}

func (m *NonVoidMethodCallMutator) EnterAssignExpression(ctx antlr.ParserRuleContext) {
	if ctx.GetChildCount() != 3 {
		return
	}
	right, ok := asRule(ctx.GetChild(2))
	if !ok || !isMethodCall(right) {
		return
	}
	if m.registry == nil {
		return
	}
	left := textOf(ctx.GetChild(0))
	method, ok := enclosingMethodName(ctx)
	if !ok {
		return
	}
	resolved, ok := m.registry.ResolveExpression(method, left)
	if !ok {
		return
	}
	if strings.Contains(left, ".") {
		value, ok := apextype.DefaultValue(resolved.Type, "")
		if !ok {
			value = "null"
		}
		m.createFromRule(right, value)
		return
	}
	m.createFromRule(right, defaultValueOfTypeName(resolved.TypeName))
}

// isMethodCall reports whether a node or one of its children is a method
// call or a dot expression.
func isMethodCall(node antlr.ParserRuleContext) bool {
	if isCallNode(node) {
		return true
	}
	for _, child := range node.GetChildren() {
		if isCallNode(child) {
			return true
		}
	}
	return false
}

func isCallNode(node antlr.Tree) bool {
	switch node.(type) {
	case *parser.MethodCallExpressionContext, *parser.DotExpressionContext:
		return true
	}
	return false
}

var defaultValuesByTypeName = map[string]string{
	"string":  "''",
	"id":      "''",
	"integer": "0",
	"int":     "0",
	"long":    "0L",
	"double":  "0.0",
	"decimal": "0.0",
	"boolean": "false",
	"blob":    "Blob.valueOf('')",
}

func defaultValueOfTypeName(typeName string) string {
	lower := strings.ToLower(typeName)
	if strings.HasSuffix(lower, "[]") {
		return "new List<" + typeName[:len(typeName)-2] + ">()"
	}
	if strings.HasPrefix(lower, "list<") || strings.HasPrefix(lower, "set<") || strings.HasPrefix(lower, "map<") {
		return "new " + typeName + "()"
	}
	if value, ok := defaultValuesByTypeName[lower]; ok {
		return value
	}
	return "null"
}

// VoidMethodCallMutator removes a statement that is a method call or a
// dot expression.
type VoidMethodCallMutator struct{ base }

func NewVoidMethodCallMutator() *VoidMethodCallMutator {
	return &VoidMethodCallMutator{newBase("VoidMethodCallMutator", nil)}
}

func (m *VoidMethodCallMutator) EnterExpressionStatement(ctx antlr.ParserRuleContext) {
	if ctx.GetChildCount() != 2 {
		return
	}
	if !isCallNode(ctx.GetChild(0)) {
		return
	}
	m.createFromRule(ctx, "")
}
