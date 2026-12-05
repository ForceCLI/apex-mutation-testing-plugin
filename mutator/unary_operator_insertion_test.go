package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/unaryOperatorInsertionMutator.integration.test.ts.
func TestUnaryOperatorInsertionMutator(t *testing.T) {
	// Upstream discovers the types without a matcher, and runs the cases
	// that pass no registry with a mutator that has none.
	plain := mutateWith(nil, func(*apextype.Registry) []Mutator {
		return []Mutator{NewUnaryOperatorInsertionMutator(nil)}
	})
	typeAware := mutateWith(nil, func(registry *apextype.Registry) []Mutator {
		return []Mutator{NewUnaryOperatorInsertionMutator(registry)}
	})
	targetsIndex := every(`a mutation of "i"`, func(m *Mutation) bool { return m.Text == "i" })
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with a variable reference in a return statement: Then should generate only 2 pre-op mutations (++x, --x), skipping equivalent post-op (x++, x--)",
			code: `
        public class TestClass {
          public Integer test() {
            Integer x = 5;
            return x;
          }
        }
      `,
			covered: []int{5},
			mutate:  plain,
			checks:  []check{named("UnaryOperatorInsertionMutator", count(2), contains("++x", "--x"))},
		},
		{
			name: "Given Apex code with a variable reference outside a return statement: Then should generate all 4 mutations (x++, ++x, x--, --x)",
			code: `
        public class TestClass {
          public Integer test() {
            Integer x = 5;
            Integer y = x;
            return y;
          }
        }
      `,
			covered: []int{5},
			mutate:  plain,
			checks:  []check{named("UnaryOperatorInsertionMutator", count(4), contains("x++", "++x", "x--", "--x"))},
		},
		{
			name: "Given Apex code with a literal: Then should NOT generate mutations for numeric literals",
			code: `
        public class TestClass {
          public Integer test() {
            return 42;
          }
        }
      `,
			covered: []int{4},
			mutate:  plain,
			checks:  []check{named("UnaryOperatorInsertionMutator", count(0))},
		},
		{
			name: "Given Apex code with variable on uncovered line: Then should not generate mutations",
			code: `
        public class TestClass {
          public Integer test() {
            Integer x = 5;
            return x;
          }
        }
      `,
			covered: []int{4},
			mutate:  plain,
			checks:  []check{named("UnaryOperatorInsertionMutator", count(0))},
		},
		{
			name: "Given Apex code with a dot method call on a variable: Then should NOT generate UOI mutations for the receiver",
			code: `
        public class TestClass {
          public String test() {
            String result = 'hello';
            return result.toLowerCase();
          }
        }
      `,
			covered: []int{5},
			mutate:  typeAware,
			checks:  []check{named("UnaryOperatorInsertionMutator", count(0))},
		},
		{
			name: "Given Apex code with an array access: Then should NOT mutate the receiver but SHOULD mutate the index (arr[i++] is valid, arr++[i] is not)",
			code: `
        public class TestClass {
          public void test(List<Integer> nums, Integer i) {
            Integer x = nums[i];
          }
        }
      `,
			covered: []int{4},
			mutate:  plain,
			checks:  []check{named("UnaryOperatorInsertionMutator", count(4), contains("i++", "++i", "i--", "--i"), targetsIndex)},
		},
		{
			name: "Given Apex code with a static method call on a type-name namespace (e.g., String.isBlank): Then should NOT generate UOI mutations on the type-name receiver",
			code: `
        public class TestClass {
          public Boolean test(String searchTerm) {
            return String.isBlank(searchTerm);
          }
        }
      `,
			covered: []int{4},
			mutate:  typeAware,
			checks:  []check{named("UnaryOperatorInsertionMutator", count(0))},
		},
		{
			name: "Given Apex code that returns a SOQL literal: Then should NOT generate UOI mutations on the SOQL primary",
			code: `
        public class TestClass {
          public List<Contact> q(String searchPattern) {
            return [SELECT Id, Name FROM Contact WHERE Name LIKE :searchPattern LIMIT 25];
          }
        }
      `,
			covered: []int{4},
			mutate:  typeAware,
			checks:  []check{named("UnaryOperatorInsertionMutator", count(0))},
		},
		{
			name: "Given Apex code with throw statement containing method call: Then should NOT generate UOI mutations",
			code: `
        public class TestClass {
          public void test() {
            try {
              doSomething();
            } catch (Exception e) {
              throw new AuraHandledException(e.getMessage());
            }
          }
        }
      `,
			covered: []int{7},
			mutate:  typeAware,
			checks:  []check{named("UnaryOperatorInsertionMutator", count(0))},
		},
		{
			name: "Given Apex code with a non-numeric variable: Then should NOT generate UOI mutations for String variable",
			code: `
        public class TestClass {
          public String test() {
            String s = 'test';
            return s;
          }
        }
      `,
			covered: []int{5},
			mutate:  typeAware,
			checks:  []check{named("UnaryOperatorInsertionMutator", count(0))},
		},
		{
			name: "Given Apex code with a numeric variable and TypeRegistry in a return statement: Then should generate only 2 pre-op mutations (++x, --x)",
			code: `
        public class TestClass {
          public Integer test() {
            Integer x = 5;
            return x;
          }
        }
      `,
			covered: []int{5},
			mutate:  typeAware,
			checks:  []check{named("UnaryOperatorInsertionMutator", count(2), contains("++x", "--x"))},
		},
		{
			name: "Given Apex code with a variable but no TypeRegistry in a return statement: Then should generate 2 pre-op mutations (permissive fallback, post-op skipped in return)",
			code: `
        public class TestClass {
          public String test() {
            String s = 'test';
            return s;
          }
        }
      `,
			covered: []int{5},
			mutate:  plain,
			checks:  []check{named("UnaryOperatorInsertionMutator", count(2), contains("++s", "--s"))},
		},
	})
}
