package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/arithmeticOperatorDeletionMutator.integration.test.ts.
func TestArithmeticOperatorDeletionMutator(t *testing.T) {
	plain := mutateWith(nil, func(*apextype.Registry) []Mutator {
		return []Mutator{NewArithmeticOperatorDeletionMutator(nil)}
	})
	typeAware := mutateWith(classMatcher, func(registry *apextype.Registry) []Mutator {
		return []Mutator{NewArithmeticOperatorDeletionMutator(registry)}
	})
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with a + b: Then should generate two mutations: a and b",
			code: `
        public class TestClass {
          public void test() {
            Integer result = a + b;
          }
        }
      `,
			covered: []int{4},
			mutate:  plain,
			checks: []check{
				count(2),
				replacementAt(0, "a"),
				replacementAt(1, "b"),
				nameAt(0, "ArithmeticOperatorDeletionMutator"),
			},
		},
		{
			name: "Given Apex code with string concatenation: Then should NOT generate mutations for string + string",
			code: `
        public class TestClass {
          public void test() {
            String result = 'hello' + 'world';
          }
        }
      `,
			covered: []int{4},
			mutate:  plain,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with multiplication: Then should generate two mutations for a * b",
			code: `
        public class TestClass {
          public void test() {
            Integer result = x * y;
          }
        }
      `,
			covered: []int{4},
			mutate:  plain,
			checks:  []check{count(2), replacementAt(0, "x"), replacementAt(1, "y")},
		},
		{
			name: "Given Apex code with arithmetic on uncovered lines: Then should not generate mutations",
			code: `
        public class TestClass {
          public void test() {
            Integer result = a + b;
          }
        }
      `,
			covered: []int{5},
			mutate:  plain,
			checks:  []check{count(0)},
		},
		{
			name: "Given type-aware mode with String variable addition: Then should NOT generate mutations for String concatenation",
			code: `
        public class TestClass {
          public void test() {
            String name = 'hello';
            String result = name + ' world';
          }
        }
      `,
			covered: []int{5},
			mutate:  typeAware,
			checks:  []check{count(0)},
		},
		{
			name: "Given type-aware mode with Integer variable addition: Then should generate mutations for numeric addition",
			code: `
        public class TestClass {
          public void test() {
            Integer a = 1;
            Integer b = 2;
            Integer result = a + b;
          }
        }
      `,
			covered: []int{6},
			mutate:  typeAware,
			checks:  []check{count(2), replacementAt(0, "a"), replacementAt(1, "b")},
		},
		{
			name: "Given a non-numeric operand with an operator other than +: Then mutations are still generated",
			code: `
        public class TestClass {
          public void test() {
            String s = 'x';
            Integer n = 1;
            Object r = s - n;
          }
        }
      `,
			covered: []int{6},
			mutate:  typeAware,
			checks:  []check{exactly("s", "n")},
		},
		{
			name: "Given a literal that merely ends in the identity element: Then both mutations are still generated",
			code: `
        public class TestClass {
          public void test() {
            Decimal result = a * 21.0;
          }
        }
      `,
			covered: []int{4},
			mutate:  plain,
			checks:  []check{exactly("a", "21.0")},
		},
	})
}
