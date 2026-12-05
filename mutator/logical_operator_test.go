package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/logicalOperatorMutator.integration.test.ts.
func TestLogicalOperatorMutator(t *testing.T) {
	mutate := mutateWith(nil, func(*apextype.Registry) []Mutator {
		return []Mutator{NewLogicalOperatorMutator()}
	})
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with && operator: Then should generate mutation replacing && with ||",
			code: `
        public class TestClass {
          public void test() {
            if (a && b) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "||"), nameAt(0, "LogicalOperatorMutator")},
		},
		{
			name: "Given Apex code with || operator: Then should generate mutation replacing || with &&",
			code: `
        public class TestClass {
          public void test() {
            if (x || y) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "&&"), nameAt(0, "LogicalOperatorMutator")},
		},
		{
			name: "Given Apex code with nested logical operators: Then should generate mutations for each operator",
			code: `
        public class TestClass {
          public void test() {
            Boolean result = (a && b) || (c && d);
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(3), replacementCount("||", 2), replacementCount("&&", 1)},
		},
		{
			name: "Given Apex code with logical operators on uncovered lines: Then should not generate mutations",
			code: `
        public class TestClass {
          public void test() {
            if (a && b) {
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
