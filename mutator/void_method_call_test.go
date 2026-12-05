package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/voidMethodCallMutator.integration.test.ts.
func TestVoidMethodCallMutator(t *testing.T) {
	mutate := mutateWith(nil, func(*apextype.Registry) []Mutator {
		return []Mutator{NewVoidMethodCallMutator()}
	})
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with System.debug call: Then should generate mutation to remove the call",
			code: `
        public class TestClass {
          public void test() {
            System.debug('test');
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, ""), nameAt(0, "VoidMethodCallMutator")},
		},
		{
			name: "Given Apex code with simple method call: Then should generate mutation to remove the call",
			code: `
        public class TestClass {
          public void test() {
            doSomething();
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "")},
		},
		{
			name: "Given Apex code with object method call: Then should generate mutation to remove the call",
			code: `
        public class TestClass {
          public void test() {
            someLogger.log('message');
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "")},
		},
		{
			name: "Given Apex code with multiple void method calls: Then should generate mutations for each call",
			code: `
        public class TestClass {
          public void test() {
            System.debug('start');
            doSomething();
            System.debug('end');
          }
        }
      `,
			covered: []int{4, 5, 6},
			mutate:  mutate,
			checks:  []check{count(3)},
		},
		{
			name: "Given Apex code with assignment (not void call): Then should not generate mutations",
			code: `
        public class TestClass {
          public void test() {
            Integer x = getValue();
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with return statement: Then should not generate mutations",
			code: `
        public class TestClass {
          public Integer test() {
            return getValue();
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with void call on uncovered lines: Then should not generate mutations",
			code: `
        public class TestClass {
          public void test() {
            System.debug('test');
          }
        }
      `,
			covered: []int{5},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with DML operations: Then should generate mutation for insert call",
			code: `
        public class TestClass {
          public void test() {
            insert account;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
	})
}
