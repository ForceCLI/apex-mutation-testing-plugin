package mutator

import (
	"slices"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// outcome is what a transcribed case asserts on: the mutations of a class
// and the parse they refer to.
type outcome struct {
	mutations []*Mutation
	parsed    *Parsed
}

// mutateFunc parses code and returns the mutations recorded on the covered
// lines.  Each test file defines the functions its upstream file defines.
type mutateFunc func(t *testing.T, code string, covered map[int]bool) outcome

// mutateWith returns a mutateFunc.  The types of the class are discovered
// with the matchers newMatchers returns, or with none when it is nil, and
// build returns the mutators for the registry.  A case that upstream runs
// without a type registry uses a build that passes nil to the constructor.
func mutateWith(newMatchers func() []apextype.Matcher, build func(registry *apextype.Registry) []Mutator) mutateFunc {
	return func(t *testing.T, code string, covered map[int]bool) outcome {
		t.Helper()
		parsed := Parse(code)
		var matchers []apextype.Matcher
		if newMatchers != nil {
			matchers = newMatchers()
		}
		registry, err := apextype.Discover(parsed.Tree, matchers)
		if err != nil {
			t.Fatalf("discover types: %v", err)
		}
		mutations := NewListener(build(registry), covered, nil, nil, "").Walk(parsed.Tree)
		return outcome{mutations: mutations, parsed: parsed}
	}
}

// classMatcher returns the matchers of upstream's
// new TypeDiscoverer().withMatcher(new ApexClassTypeMatcher(new Set())).
func classMatcher() []apextype.Matcher {
	return []apextype.Matcher{apextype.NewClassMatcher(nil)}
}

// classAndSObjectMatchers returns a function that builds a class matcher
// without names and an sObject matcher of the given names.
func classAndSObjectMatchers(schema apextype.SchemaProvider, sObjects ...string) func() []apextype.Matcher {
	return func() []apextype.Matcher {
		return []apextype.Matcher{apextype.NewClassMatcher(nil), apextype.NewSObjectMatcher(sObjects, schema)}
	}
}

// fieldSchema is a schema provider over a fixed set of fields, keyed by
// "object.field" in lower case.
type fieldSchema map[string]apextype.Type

func (s fieldSchema) Describe([]string) error { return nil }

func (s fieldSchema) FieldType(typeName, fieldPath string) (apextype.Type, bool) {
	fieldType, ok := s[strings.ToLower(typeName)+"."+strings.ToLower(fieldPath)]
	return fieldType, ok
}

// rewrite returns the source with the tokens of a mutation replaced by its
// replacement, as upstream's MutantGenerator.mutate does.
func rewrite(parsed *Parsed, mutation *Mutation) string {
	var source strings.Builder
	start, end := mutation.Start.GetTokenIndex(), mutation.End.GetTokenIndex()
	for _, token := range parsed.Tokens.GetAllTokens() {
		index := token.GetTokenIndex()
		switch {
		case index == start:
			source.WriteString(mutation.Replacement)
		case index > start && index <= end:
		case token.GetTokenType() != antlr.TokenEOF:
			source.WriteString(token.GetText())
		}
	}
	return source.String()
}

// check is one assertion of a case.
type check func(t *testing.T, o outcome)

// mutationCase is one upstream test case.
type mutationCase struct {
	name    string
	code    string
	covered []int
	mutate  mutateFunc
	checks  []check
}

func runCases(t *testing.T, cases []mutationCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			o := c.mutate(t, c.code, lines(c.covered...))
			for _, assert := range c.checks {
				assert(t, o)
			}
		})
	}
}

// count asserts the number of mutations.
func count(want int) check {
	return func(t *testing.T, o outcome) {
		t.Helper()
		if len(o.mutations) != want {
			t.Fatalf("%d mutations %q, want %d", len(o.mutations), replacements(o.mutations), want)
		}
	}
}

// atLeast asserts a minimum number of mutations.
func atLeast(want int) check {
	return func(t *testing.T, o outcome) {
		t.Helper()
		if len(o.mutations) < want {
			t.Fatalf("%d mutations %q, want at least %d", len(o.mutations), replacements(o.mutations), want)
		}
	}
}

// exactly asserts the replacements of all mutations, in order.
func exactly(want ...string) check {
	return func(t *testing.T, o outcome) {
		t.Helper()
		if got := replacements(o.mutations); !slices.Equal(got, want) {
			t.Fatalf("replacements = %q, want %q", got, want)
		}
	}
}

// sorted asserts the replacements of all mutations, in any order.
func sorted(want ...string) check {
	return func(t *testing.T, o outcome) {
		t.Helper()
		got := replacements(o.mutations)
		slices.Sort(got)
		want = slices.Clone(want)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("sorted replacements = %q, want %q", got, want)
		}
	}
}

// contains asserts that each replacement is that of some mutation.
func contains(want ...string) check {
	return func(t *testing.T, o outcome) {
		t.Helper()
		got := replacements(o.mutations)
		for _, replacement := range want {
			if !slices.Contains(got, replacement) {
				t.Errorf("replacements = %q, want one to be %q", got, replacement)
			}
		}
	}
}

// replacementCount asserts how many mutations have a replacement.
func replacementCount(replacement string, want int) check {
	return func(t *testing.T, o outcome) {
		t.Helper()
		got := 0
		for _, mutation := range o.mutations {
			if mutation.Replacement == replacement {
				got++
			}
		}
		if got != want {
			t.Errorf("%d mutations with replacement %q, want %d", got, replacement, want)
		}
	}
}

// at asserts on the mutation at an index.
func at(index int, assert func(t *testing.T, mutation *Mutation)) check {
	return func(t *testing.T, o outcome) {
		t.Helper()
		if index >= len(o.mutations) {
			t.Fatalf("no mutation at index %d of %q", index, replacements(o.mutations))
		}
		assert(t, o.mutations[index])
	}
}

// replacementAt asserts the replacement of the mutation at an index.
func replacementAt(index int, want string) check {
	return at(index, func(t *testing.T, mutation *Mutation) {
		t.Helper()
		if mutation.Replacement != want {
			t.Errorf("replacement %d = %q, want %q", index, mutation.Replacement, want)
		}
	})
}

// nameAt asserts the mutator name of the mutation at an index.
func nameAt(index int, want string) check {
	return at(index, func(t *testing.T, mutation *Mutation) {
		t.Helper()
		if mutation.Name != want {
			t.Errorf("name %d = %q, want %q", index, mutation.Name, want)
		}
	})
}

// textContainsAt asserts that the target text of the mutation at an index
// contains each of the parts.
func textContainsAt(index int, parts ...string) check {
	return at(index, func(t *testing.T, mutation *Mutation) {
		t.Helper()
		for _, part := range parts {
			if !strings.Contains(mutation.Text, part) {
				t.Errorf("text %d = %q, want it to contain %q", index, mutation.Text, part)
			}
		}
	})
}

// named applies checks to the mutations of one mutator, as upstream's
// mutations.filter(m => m.mutationName === name) does.
func named(name string, checks ...check) check {
	return func(t *testing.T, o outcome) {
		t.Helper()
		filtered := outcome{parsed: o.parsed}
		for _, mutation := range o.mutations {
			if mutation.Name == name {
				filtered.mutations = append(filtered.mutations, mutation)
			}
		}
		for _, assert := range checks {
			assert(t, filtered)
		}
	}
}

// some asserts that a mutation satisfies the predicate.
func some(description string, predicate func(mutation *Mutation) bool) check {
	return func(t *testing.T, o outcome) {
		t.Helper()
		if !slices.ContainsFunc(o.mutations, predicate) {
			t.Errorf("no mutation %s among %q", description, replacements(o.mutations))
		}
	}
}

// every asserts that all mutations satisfy the predicate.
func every(description string, predicate func(mutation *Mutation) bool) check {
	return func(t *testing.T, o outcome) {
		t.Helper()
		for index, mutation := range o.mutations {
			if !predicate(mutation) {
				t.Errorf("mutation %d (%q -> %q) is not %s", index, mutation.Text, mutation.Replacement, description)
			}
		}
	}
}

// sourceCheck is an assertion on the source a mutation produces.
type sourceCheck func(t *testing.T, source string)

func has(part string) sourceCheck {
	return func(t *testing.T, source string) {
		t.Helper()
		if !strings.Contains(source, part) {
			t.Errorf("mutated source does not contain %q:\n%s", part, source)
		}
	}
}

func lacks(part string) sourceCheck {
	return func(t *testing.T, source string) {
		t.Helper()
		if strings.Contains(source, part) {
			t.Errorf("mutated source contains %q:\n%s", part, source)
		}
	}
}

// appliedAt asserts on the source that results from applying the mutation
// at an index.
func appliedAt(index int, checks ...sourceCheck) check {
	return func(t *testing.T, o outcome) {
		t.Helper()
		if index >= len(o.mutations) {
			t.Fatalf("no mutation at index %d of %q", index, replacements(o.mutations))
		}
		source := rewrite(o.parsed, o.mutations[index])
		for _, assert := range checks {
			assert(t, source)
		}
	}
}

// appliedFor asserts that a mutation has the replacement, and on the
// source that results from applying the first such mutation.
func appliedFor(replacement string, checks ...sourceCheck) check {
	return func(t *testing.T, o outcome) {
		t.Helper()
		index := slices.IndexFunc(o.mutations, func(m *Mutation) bool { return m.Replacement == replacement })
		if index < 0 {
			t.Fatalf("no mutation with replacement %q among %q", replacement, replacements(o.mutations))
		}
		appliedAt(index, checks...)(t, o)
	}
}

// first asserts that a mutation satisfies the predicate, and applies
// assert, when it is not nil, to the first such mutation.
func first(description string, predicate func(mutation *Mutation) bool, assert func(t *testing.T, mutation *Mutation)) check {
	return func(t *testing.T, o outcome) {
		t.Helper()
		index := slices.IndexFunc(o.mutations, predicate)
		if index < 0 {
			t.Fatalf("no mutation %s among %q", description, replacements(o.mutations))
		}
		if assert != nil {
			assert(t, o.mutations[index])
		}
	}
}
