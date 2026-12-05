package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/memberVariableMutator.integration.test.ts.
func TestMemberVariableMutator(t *testing.T) {
	mutate := mutateWith(nil, func(*apextype.Registry) []Mutator {
		return []Mutator{NewMemberVariableMutator()}
	})
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with initialized member variable: Then should generate mutation removing the initializer",
			code: `
        public class TestClass {
          private Integer count = 5;
        }
      `,
			covered: []int{3},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "count"), nameAt(0, "MemberVariableMutator")},
		},
		{
			name: "Given Apex code with uninitialized member variable: Then should NOT generate any mutations",
			code: `
        public class TestClass {
          private Integer count;
        }
      `,
			covered: []int{3},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with boolean member variable: Then should generate mutation removing the initializer",
			code: `
        public class TestClass {
          private Boolean isActive = true;
        }
      `,
			covered: []int{3},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "isActive")},
		},
		{
			name: "Given Apex code with null-initialized member variable: Then should NOT generate any mutations (null is the Apex default, equivalent mutant)",
			code: `
        public class TestClass {
          private String name = null;
        }
      `,
			covered: []int{3},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with member variable on uncovered line: Then should not generate mutations",
			code: `
        public class TestClass {
          private Integer count = 5;
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
	})
}
