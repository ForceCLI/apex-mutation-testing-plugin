package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// lines returns a set of line numbers.
func lines(numbers ...int) map[int]bool {
	set := map[int]bool{}
	for _, number := range numbers {
		set[number] = true
	}
	return set
}

// mutate parses code and returns the mutations the mutators record on the
// covered lines.  build receives the registry of the class, discovered
// with the given matchers, and returns the mutators; a test of a mutator
// without type information ignores the registry or passes nil to the
// constructor.
func mutate(t *testing.T, code string, covered map[int]bool, matchers []apextype.Matcher, build func(registry *apextype.Registry) []Mutator) []*Mutation {
	t.Helper()
	parsed := Parse(code)
	registry, err := apextype.Discover(parsed.Tree, matchers)
	if err != nil {
		t.Fatalf("discover types: %v", err)
	}
	return NewListener(build(registry), covered, nil, nil, code).Walk(parsed.Tree)
}

// replacements returns the replacement of each mutation, in order.
func replacements(mutations []*Mutation) []string {
	texts := make([]string, len(mutations))
	for index, mutation := range mutations {
		texts[index] = mutation.Replacement
	}
	return texts
}
