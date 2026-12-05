package apextype

import (
	"testing"

	"github.com/antlr4-go/antlr/v4"
	"github.com/octoberswimmer/apexfmt/parser"
)

// parse returns the parse tree of an Apex class.  The mutator package has
// the parse function the plugin uses; it imports this package, so the
// tests here build the parser themselves.
func parse(source string) antlr.ParseTree {
	lexer, release := parser.NewApexLexerWithPrivateATN(antlr.NewInputStream(source))
	defer release()
	lexer.RemoveErrorListeners()
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	engine, releaseEngine := parser.AcquireParserEngine()
	defer releaseEngine()
	p := engine.NewApexParser(stream)
	p.RemoveErrorListeners()
	return p.CompilationUnit()
}

// discover parses code and returns the registry of its declarations.
func discover(t *testing.T, code string, matchers ...Matcher) *Registry {
	t.Helper()
	registry, err := Discover(parse(code), matchers)
	if err != nil {
		t.Fatalf("discover types: %v", err)
	}
	return registry
}

// fakeMatcher is a matcher that records the calls it receives, as
// upstream's vi.fn() mocks do.
type fakeMatcher struct {
	// matches decides Matches.  A nil function matches nothing.
	matches func(typeName string) bool
	// fieldType is what FieldType returns when hasFieldType is set.
	fieldType    Type
	hasFieldType bool
	// onPopulate, when not nil, runs in Populate.
	onPopulate func()

	collectCalls   []string
	fieldTypeCalls [][2]string
	populateCalls  int
}

func (m *fakeMatcher) Matches(typeName string) bool {
	return m.matches != nil && m.matches(typeName)
}

func (m *fakeMatcher) Collect(typeName string) {
	m.collectCalls = append(m.collectCalls, typeName)
}

func (m *fakeMatcher) Populate() error {
	m.populateCalls++
	if m.onPopulate != nil {
		m.onPopulate()
	}
	return nil
}

func (m *fakeMatcher) FieldType(objectType, fieldName string) (Type, bool) {
	m.fieldTypeCalls = append(m.fieldTypeCalls, [2]string{objectType, fieldName})
	return m.fieldType, m.hasFieldType
}

func matchAll(string) bool { return true }

// assertResolved asserts that a type was resolved and equals want in
// every field, as upstream's toEqual does.
func assertResolved(t *testing.T, got Resolved, ok bool, want Resolved) {
	t.Helper()
	if !ok {
		t.Fatalf("not resolved, want %+v", want)
	}
	if got != want {
		t.Errorf("resolved %+v, want %+v", got, want)
	}
}

// assertTypeAndName asserts the type and type name of a resolved type and
// nothing else, as upstream's expect.objectContaining does.
func assertTypeAndName(t *testing.T, got Resolved, ok bool, wantType Type, wantName string) {
	t.Helper()
	if !ok {
		t.Fatalf("not resolved, want %s %q", wantType, wantName)
	}
	if got.Type != wantType || got.TypeName != wantName {
		t.Errorf("resolved %s %q, want %s %q", got.Type, got.TypeName, wantType, wantName)
	}
}

func assertElementType(t *testing.T, got Resolved, want string) {
	t.Helper()
	if !got.HasElementType || got.ElementType != want {
		t.Errorf("element type %q (present: %v), want %q", got.ElementType, got.HasElementType, want)
	}
}

func assertNoElementType(t *testing.T, got Resolved) {
	t.Helper()
	if got.HasElementType || got.ElementType != "" {
		t.Errorf("element type %q (present: %v), want none", got.ElementType, got.HasElementType)
	}
}

func assertUnresolved(t *testing.T, got Resolved, ok bool) {
	t.Helper()
	if ok {
		t.Errorf("resolved %+v, want no type", got)
	}
}
