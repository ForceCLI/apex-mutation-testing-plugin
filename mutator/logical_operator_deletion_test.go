package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/logicalOperatorDeletionMutator.integration.test.ts.
func TestLogicalOperatorDeletionMutator(t *testing.T) {
	mutate := mutateWith(nil, func(*apextype.Registry) []Mutator {
		return []Mutator{NewLogicalOperatorDeletionMutator()}
	})
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with && and non-identity operands: Then should generate 2 mutations: left operand and right operand",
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
			checks: []check{
				count(2),
				replacementAt(0, "a"),
				replacementAt(1, "b"),
				nameAt(0, "LogicalOperatorDeletionMutator"),
			},
		},
		{
			name: "Given Apex code with && where right operand is true (identity): Then should generate only 1 mutation: left operand (skipping equivalent → left)",
			code: `
        public class TestClass {
          public void test() {
            if (a && true) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "true")},
		},
		{
			name: "Given Apex code with && where left operand is true (identity): Then should generate only 1 mutation: right operand (skipping equivalent → right)",
			code: `
        public class TestClass {
          public void test() {
            if (true && b) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "true")},
		},
		{
			name: "Given Apex code with || and non-identity operands: Then should generate 2 mutations: left operand and right operand",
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
			checks:  []check{count(2), replacementAt(0, "x"), replacementAt(1, "y")},
		},
		{
			name: "Given Apex code with || where right operand is false (identity): Then should generate only 1 mutation: left operand (skipping equivalent → left)",
			code: `
        public class TestClass {
          public void test() {
            if (x || false) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "false")},
		},
		{
			name: "Given Apex code with || where left operand is false (identity): Then should generate only 1 mutation: right operand (skipping equivalent → right)",
			code: `
        public class TestClass {
          public void test() {
            if (false || y) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "false")},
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
