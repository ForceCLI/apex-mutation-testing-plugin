package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/bitwiseOperatorMutator.integration.test.ts.
func TestBitwiseOperatorMutator(t *testing.T) {
	mutate := mutateWith(nil, func(*apextype.Registry) []Mutator {
		return []Mutator{NewBitwiseOperatorMutator()}
	})
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with & operator: Then should generate mutation replacing & with |",
			code: `
        public class TestClass {
          public void test() {
            Integer result = a & b;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "|"), nameAt(0, "BitwiseOperatorMutator")},
		},
		{
			name: "Given Apex code with | operator: Then should generate mutation replacing | with &",
			code: `
        public class TestClass {
          public void test() {
            Integer result = a | b;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "&"), nameAt(0, "BitwiseOperatorMutator")},
		},
		{
			name: "Given Apex code with ^ operator: Then should generate mutation replacing ^ with &",
			code: `
        public class TestClass {
          public void test() {
            Integer result = a ^ b;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "&"), nameAt(0, "BitwiseOperatorMutator")},
		},
		{
			name: "Given Apex code with bitwise operators on uncovered lines: Then should not generate mutations",
			code: `
        public class TestClass {
          public void test() {
            Integer result = a & b;
          }
        }
      `,
			covered: []int{5},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
	})
}
