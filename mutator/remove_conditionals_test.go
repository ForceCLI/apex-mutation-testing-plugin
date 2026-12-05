package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/removeConditionalsMutator.integration.test.ts.
func TestRemoveConditionalsMutator(t *testing.T) {
	mutate := mutateWith(nil, func(*apextype.Registry) []Mutator {
		return []Mutator{NewRemoveConditionalsMutator()}
	})
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with simple if statement: Then should generate mutations replacing condition with true and false",
			code: `
        public class TestClass {
          public void test() {
            if (x > 0) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(2), replacementAt(0, "(true)"), replacementAt(1, "(false)"), nameAt(0, "RemoveConditionalsMutator")},
		},
		{
			name: "Given Apex code with if-else statement: Then should generate mutations for the condition",
			code: `
        public class TestClass {
          public void test() {
            if (condition) {
              doA();
            } else {
              doB();
            }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(2), replacementAt(0, "(true)"), replacementAt(1, "(false)")},
		},
		{
			name: "Given Apex code with nested if statements: Then should generate mutations for each if statement",
			code: `
        public class TestClass {
          public void test() {
            if (outer) {
              if (inner) {
                doSomething();
              }
            }
          }
        }
      `,
			covered: []int{4, 5},
			mutate:  mutate,
			checks:  []check{count(4)},
		},
		{
			name: "Given Apex code with else-if chain: Then should generate mutations for each condition",
			code: `
        public class TestClass {
          public void test() {
            if (a) {
              doA();
            } else if (b) {
              doB();
            } else {
              doC();
            }
          }
        }
      `,
			covered: []int{4, 6},
			mutate:  mutate,
			checks:  []check{count(4)},
		},
		{
			name: "Given Apex code with complex condition: Then should generate mutations for the whole condition",
			code: `
        public class TestClass {
          public void test() {
            if (a && b || c) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(2), replacementAt(0, "(true)"), replacementAt(1, "(false)")},
		},
		{
			name: "Given Apex code with if on uncovered lines: Then should not generate mutations",
			code: `
        public class TestClass {
          public void test() {
            if (x > 0) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{5},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with condition already true (if (true)): Then should generate only 1 mutation: (false)",
			code: `
        public class TestClass {
          public void test() {
            if (true) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "(false)")},
		},
		{
			name: "Given Apex code with condition already false (if (false)): Then should generate only 1 mutation: (true)",
			code: `
        public class TestClass {
          public void test() {
            if (false) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "(true)")},
		},
		{
			name: "Given Apex code with ternary operator: Then should not generate mutations for ternary",
			code: `
        public class TestClass {
          public Integer test() {
            return x > 0 ? 1 : 0;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
	})
}
