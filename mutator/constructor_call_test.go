package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/constructorCallMutator.integration.test.ts.
func TestConstructorCallMutator(t *testing.T) {
	mutate := mutateWith(nil, func(*apextype.Registry) []Mutator {
		return []Mutator{NewConstructorCallMutator()}
	})
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with simple constructor call: Then should generate mutation replacing with null",
			code: `
        public class TestClass {
          public void test() {
            Account acc = new Account();
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "null"), nameAt(0, "ConstructorCallMutator")},
		},
		{
			name: "Given Apex code with generic type constructor: Then should generate mutation replacing with null",
			code: `
        public class TestClass {
          public void test() {
            List<String> items = new List<String>();
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "null")},
		},
		{
			name: "Given Apex code with constructor with arguments: Then should generate mutation replacing with null",
			code: `
        public class TestClass {
          public void test() {
            Account acc = new Account(Name = 'Test');
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "null")},
		},
		{
			name: "Given Apex code with multiple constructor calls: Then should generate mutations for each constructor",
			code: `
        public class TestClass {
          public void test() {
            Account acc = new Account();
            Contact con = new Contact();
          }
        }
      `,
			covered: []int{4, 5},
			mutate:  mutate,
			checks:  []check{count(2), replacementAt(0, "null"), replacementAt(1, "null")},
		},
		{
			name: "Given Apex code with Map constructor: Then should generate mutation replacing with null",
			code: `
        public class TestClass {
          public void test() {
            Map<String, Object> data = new Map<String, Object>();
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "null")},
		},
		{
			name: "Given Apex code with Set constructor: Then should generate mutation replacing with null",
			code: `
        public class TestClass {
          public void test() {
            Set<Id> ids = new Set<Id>();
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "null")},
		},
		{
			name: "Given Apex code with constructor on uncovered lines: Then should not generate mutations",
			code: `
        public class TestClass {
          public void test() {
            Account acc = new Account();
          }
        }
      `,
			covered: []int{5},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with nested constructor calls: Then should generate mutations for inner constructors",
			code: `
        public class TestClass {
          public void test() {
            insert new Account(Name = 'Test');
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "null")},
		},
		{
			name: "Given Apex code with constructor inside throw statement: Then should NOT generate mutation to avoid throw null",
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
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with constructor in both throw and assignment: Then should only generate mutation for the assignment",
			code: `
        public class TestClass {
          public void test() {
            Account acc = new Account();
            try {
              doSomething();
            } catch (Exception e) {
              throw new AuraHandledException(e.getMessage());
            }
          }
        }
      `,
			covered: []int{4, 8},
			mutate:  mutate,
			checks:  []check{count(1), textContainsAt(0, "Account")},
		},
	})
}
