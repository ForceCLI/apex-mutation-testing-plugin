package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/negationMutator.integration.test.ts.
func TestNegationMutator(t *testing.T) {
	mutate := mutateWith(classAndSObjectMatchers(nil), func(registry *apextype.Registry) []Mutator {
		return []Mutator{NewNegationMutator(registry)}
	})
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with return statement returning variable: Then should generate mutation to negate the variable",
			code: `
        public class TestClass {
          public Integer test() {
            return x;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "-x"), nameAt(0, "NegationMutator")},
		},
		{
			name: "Given Apex code with return statement returning numeric literal: Then should generate mutation to negate the literal",
			code: `
        public class TestClass {
          public Integer test() {
            return 42;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "-42")},
		},
		{
			name: "Given Apex code with return statement already negated: Then should not generate mutation",
			code: `
        public class TestClass {
          public Integer test() {
            return -x;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with multiple return statements: Then should generate mutations for each eligible return",
			code: `
        public class TestClass {
          public Integer test(Boolean condition) {
            if (condition) {
              return x;
            }
            return y;
          }
        }
      `,
			covered: []int{5, 7},
			mutate:  mutate,
			checks:  []check{count(2), replacementAt(0, "-x"), replacementAt(1, "-y")},
		},
		{
			name: "Given Apex code with return statement returning boolean: Then should not generate mutation for Boolean return type",
			code: `
        public class TestClass {
          public Boolean test() {
            return true;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with return statement returning boolean: Then should not generate mutation for false",
			code: `
        public class TestClass {
          public Boolean test() {
            return false;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with return statement returning null: Then should not generate mutation for Object return type",
			code: `
        public class TestClass {
          public Object test() {
            return null;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with return statement returning string: Then should not generate mutation for String return type",
			code: `
        public class TestClass {
          public String test() {
            return 'hello';
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with void return: Then should not generate mutation",
			code: `
        public class TestClass {
          public void test() {
            return;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with return on uncovered lines: Then should not generate mutations",
			code: `
        public class TestClass {
          public Integer test() {
            return x;
          }
        }
      `,
			covered: []int{5},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with return statement returning expression: Then should generate mutation with parentheses around the expression",
			code: `
        public class TestClass {
          public Integer test() {
            return a + b;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "-(a+b)")},
		},
		{
			name: "Given Apex code with various numeric types: Then should generate mutation for Long return type",
			code: `
        public class TestClass {
          public Long test() {
            return x;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "-x")},
		},
		{
			name: "Given Apex code with various numeric types: Then should generate mutation for Double return type",
			code: `
        public class TestClass {
          public Double test() {
            return 3.14;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "-3.14")},
		},
		{
			name: "Given Apex code with various numeric types: Then should generate mutation for Decimal return type",
			code: `
        public class TestClass {
          public Decimal test() {
            return amount;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "-amount")},
		},
		{
			name: "Given Apex code with non-numeric return types: Then should not generate mutation for List return type",
			code: `
        public class TestClass {
          public List<String> test() {
            return items;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with non-numeric return types: Then should not generate mutation for Map return type",
			code: `
        public class TestClass {
          public Map<Id, Account> test() {
            return records;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with non-numeric return types: Then should not generate mutation for SObject return type",
			code: `
        public class TestClass {
          public Account test() {
            return acc;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with non-numeric return types: Then should not generate mutation for Date return type",
			code: `
        public class TestClass {
          public Date test() {
            return d;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
	})
}
