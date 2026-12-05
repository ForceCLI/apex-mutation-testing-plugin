package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/invertNegativesMutator.integration.test.ts.
func TestInvertNegativesMutator(t *testing.T) {
	mutate := mutateWith(nil, func(*apextype.Registry) []Mutator {
		return []Mutator{NewInvertNegativesMutator()}
	})
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with negated variable: Then should generate mutation removing the negation",
			code: `
        public class TestClass {
          public void test() {
            Integer result = -x;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "x"), nameAt(0, "InvertNegativesMutator")},
		},
		{
			name: "Given Apex code with negated literal: Then should generate mutation removing the negation",
			code: `
        public class TestClass {
          public void test() {
            Integer result = -5;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "5")},
		},
		{
			name: "Given Apex code with negated expression: Then should generate mutation removing the negation",
			code: `
        public class TestClass {
          public void test() {
            Integer result = -(a + b);
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "(a+b)")},
		},
		{
			name: "Given Apex code with multiple negations: Then should generate mutations for each negation",
			code: `
        public class TestClass {
          public void test() {
            Integer a = -x;
            Integer b = -y;
          }
        }
      `,
			covered: []int{4, 5},
			mutate:  mutate,
			checks:  []check{count(2), replacementAt(0, "x"), replacementAt(1, "y")},
		},
		{
			name: "Given Apex code with increment/decrement (not negation): Then should not generate mutations",
			code: `
        public class TestClass {
          public void test() {
            ++i;
            --j;
          }
        }
      `,
			covered: []int{4, 5},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with negation on uncovered lines: Then should not generate mutations",
			code: `
        public class TestClass {
          public void test() {
            Integer result = -x;
          }
        }
      `,
			covered: []int{5},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
	})
}
