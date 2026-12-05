package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/incrementMutator.integration.test.ts.
func TestIncrementMutator(t *testing.T) {
	mutate := mutateWith(nil, func(*apextype.Registry) []Mutator {
		return []Mutator{NewIncrementMutator()}
	})
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with prefix ++ operator: Then should generate mutation replacing ++ with --",
			code: `
        public class TestClass {
          public void test() {
            Integer i = 0;
            ++i;
          }
        }
      `,
			covered: []int{5},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "--"), nameAt(0, "IncrementMutator")},
		},
		{
			name: "Given Apex code with postfix -- operator: Then should generate mutation replacing -- with ++",
			code: `
        public class TestClass {
          public void test() {
            Integer i = 10;
            i--;
          }
        }
      `,
			covered: []int{5},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "++")},
		},
		{
			name: "Given Apex code with increment on uncovered lines: Then should not generate mutations",
			code: `
        public class TestClass {
          public void test() {
            Integer i = 0;
            ++i;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{named("IncrementMutator", count(0))},
		},
	})
}
