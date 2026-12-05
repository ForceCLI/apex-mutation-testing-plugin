package apextype

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/antlr4-go/antlr/v4"
	"github.com/octoberswimmer/apexfmt/parser"
)

// Discover walks the parse tree of a class and returns the registry of its
// methods, variables and fields.  Each declared type is offered to the
// matchers, which are then populated.  It is a port of
// src/service/typeDiscoverer.ts.
func Discover(tree antlr.ParseTree, matchers []Matcher) (*Registry, error) {
	listener := &discoverListener{
		BaseApexParserListener: &parser.BaseApexParserListener{},
		matchers:               matchers,
		methods:                map[string]Method{},
		scopes:                 map[string]map[string]string{},
		fields:                 map[string]string{},
		variables:              map[string]string{},
	}
	antlr.ParseTreeWalkerDefault.Walk(listener, tree)
	for _, matcher := range matchers {
		if err := matcher.Populate(); err != nil {
			return nil, err
		}
	}
	return NewRegistry(listener.methods, listener.scopes, listener.fields, matchers), nil
}

type discoverListener struct {
	*parser.BaseApexParserListener
	matchers []Matcher
	methods  map[string]Method
	scopes   map[string]map[string]string
	fields   map[string]string
	// variables holds the variables of the method being walked.
	variables     map[string]string
	currentMethod string
	inMethod      bool
}

var (
	genericBody = regexp.MustCompile(`<(.+)>`)
	mapBody     = regexp.MustCompile(`<(.+),(.+)>`)
)

func childText(ctx antlr.ParserRuleContext, index int) string {
	if index < 0 || index >= ctx.GetChildCount() {
		return ""
	}
	if node, ok := ctx.GetChild(index).(antlr.ParseTree); ok {
		return node.GetText()
	}
	return ""
}

func (l *discoverListener) collect(typeName string) {
	for _, matcher := range l.matchers {
		matcher.Collect(typeName)
	}
}

func (l *discoverListener) EnterMethodDeclaration(ctx *parser.MethodDeclarationContext) {
	returnType := childText(ctx, 0)
	name := childText(ctx, 1)
	l.currentMethod = name
	l.inMethod = true
	l.variables = map[string]string{}

	method := Method{ReturnType: returnType, Type: Classify(returnType, l.matchers)}
	if start := ctx.GetStart(); start != nil {
		method.StartLine = start.GetLine()
	}
	if stop := ctx.GetStop(); stop != nil {
		method.EndLine = stop.GetLine()
	}
	lower := strings.ToLower(returnType)
	switch {
	case strings.HasPrefix(lower, "list<"), strings.HasPrefix(lower, "set<"):
		if match := genericBody.FindStringSubmatch(returnType); match != nil {
			method.ElementType, method.HasElementType = match[1], true
		}
	case strings.HasPrefix(lower, "map<"):
		if match := mapBody.FindStringSubmatch(returnType); match != nil {
			method.ElementType, method.HasElementType = match[1]+","+match[2], true
		}
	case strings.HasSuffix(returnType, "[]"):
		method.ElementType, method.HasElementType = returnType[:len(returnType)-2], true
	}

	// Each overload is recorded by name and number of parameters.  The
	// name alone refers to the first overload declared.
	l.methods[name+"/"+strconv.Itoa(countParameters(ctx))] = method
	if _, exists := l.methods[name]; !exists {
		l.methods[name] = method
	}
}

// countParameters counts the commas of the parameter list that are not
// inside angle brackets.
func countParameters(ctx antlr.ParserRuleContext) int {
	list := ""
	for index := 0; index < ctx.GetChildCount(); index++ {
		if text := childText(ctx, index); strings.HasPrefix(text, "(") {
			list = text
			break
		}
	}
	if len(list) < 2 {
		return 0
	}
	inner := list[1 : len(list)-1]
	if inner == "" {
		return 0
	}
	depth, count := 0, 1
	for _, ch := range inner {
		switch {
		case ch == ',' && depth == 0:
			count++
		case ch == '<':
			depth++
		case ch == '>':
			depth--
		}
	}
	return count
}

func (l *discoverListener) ExitMethodDeclaration(*parser.MethodDeclarationContext) {
	// The scope is stored by method name, so the variables of the last
	// overload replace those of the earlier ones.
	l.scopes[l.currentMethod] = l.variables
	l.currentMethod = ""
	l.inMethod = false
	l.variables = map[string]string{}
}

func (l *discoverListener) EnterLocalVariableDeclaration(ctx *parser.LocalVariableDeclarationContext) {
	l.trackDeclaration(ctx, l.variables)
}

func (l *discoverListener) EnterFieldDeclaration(ctx *parser.FieldDeclarationContext) {
	l.trackDeclaration(ctx, l.fields)
}

// trackDeclaration records each child after the first as a variable of
// the type the first child names.  The declarators are one child, such as
// "x=5,y=6", so the name recorded is the text before the first "=".
func (l *discoverListener) trackDeclaration(ctx antlr.ParserRuleContext, target map[string]string) {
	typeName := childText(ctx, 0)
	l.collect(typeName)
	for index := 1; index < ctx.GetChildCount(); index++ {
		name, _, _ := strings.Cut(childText(ctx, index), "=")
		target[name] = strings.ToLower(typeName)
	}
}

func (l *discoverListener) EnterFormalParameter(ctx *parser.FormalParameterContext) {
	count := ctx.GetChildCount()
	l.declare(childText(ctx, count-2), childText(ctx, count-1))
}

func (l *discoverListener) EnterEnhancedForControl(ctx *parser.EnhancedForControlContext) {
	l.declare(childText(ctx, 0), childText(ctx, 1))
}

// EnterCatchClause reads "catch ( Type name ) block": the type and the
// name are the fourth and third children from the end.
func (l *discoverListener) EnterCatchClause(ctx *parser.CatchClauseContext) {
	count := ctx.GetChildCount()
	l.declare(childText(ctx, count-4), childText(ctx, count-3))
}

func (l *discoverListener) declare(typeName, name string) {
	l.variables[name] = strings.ToLower(typeName)
	l.collect(typeName)
}

// SchemaProvider describes sObjects and returns the types of their fields.
type SchemaProvider interface {
	Describe(names []string) error
	FieldType(typeName, fieldPath string) (Type, bool)
}

// ClassMatcher recognizes the Apex classes a class depends on.
type ClassMatcher struct {
	names     map[string]bool
	collected []string
	seen      map[string]bool
}

// NewClassMatcher returns a matcher of the given class names.  Matching is
// case-sensitive.
func NewClassMatcher(names []string) *ClassMatcher {
	return &ClassMatcher{names: toSet(names), seen: map[string]bool{}}
}

func toSet(names []string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}
	return set
}

func (m *ClassMatcher) Matches(typeName string) bool { return m.names[typeName] }

func (m *ClassMatcher) Collect(typeName string) {
	if m.Matches(typeName) && !m.seen[typeName] {
		m.seen[typeName] = true
		m.collected = append(m.collected, typeName)
	}
}

// Collected returns the matched type names in the order they were found.
func (m *ClassMatcher) Collected() []string { return m.collected }

func (m *ClassMatcher) Populate() error { return nil }

func (m *ClassMatcher) FieldType(string, string) (Type, bool) { return "", false }

// SObjectMatcher recognizes the sObjects a class depends on and resolves
// the types of their fields through a schema provider.
type SObjectMatcher struct {
	ClassMatcher
	schema SchemaProvider
}

// NewSObjectMatcher returns a matcher of the given sObject names.  schema
// may be nil.
func NewSObjectMatcher(names []string, schema SchemaProvider) *SObjectMatcher {
	return &SObjectMatcher{ClassMatcher: ClassMatcher{names: toSet(names), seen: map[string]bool{}}, schema: schema}
}

// Populate describes the sObjects found in the class.
func (m *SObjectMatcher) Populate() error {
	if m.schema == nil {
		return nil
	}
	return m.schema.Describe(m.collected)
}

func (m *SObjectMatcher) FieldType(objectType, fieldName string) (Type, bool) {
	if m.schema == nil {
		return "", false
	}
	return m.schema.FieldType(objectType, fieldName)
}
