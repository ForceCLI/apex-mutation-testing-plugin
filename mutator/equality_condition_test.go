package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/equalityConditionMutator.integration.test.ts.
func TestEqualityConditionMutator(t *testing.T) {
	mutate := mutateWith(nil, func(*apextype.Registry) []Mutator {
		return []Mutator{NewEqualityConditionMutator()}
	})
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with == operator: Then should generate mutation replacing == with !=",
			code: `
        public class TestClass {
          public void test() {
            if (a == b) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "!="), nameAt(0, "EqualityConditionMutator")},
		},
		{
			name: "Given Apex code with != operator: Then should generate mutation replacing != with ==",
			code: `
        public class TestClass {
          public void test() {
            if (x != y) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "==")},
		},
		{
			name: "Given Apex code with equality operators on uncovered lines: Then should not generate mutations",
			code: `
        public class TestClass {
          public void test() {
            if (a == b) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{5},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
	})
}
