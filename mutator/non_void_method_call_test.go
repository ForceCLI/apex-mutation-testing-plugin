package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/nonVoidMethodCallMutator.integration.test.ts.
func TestNonVoidMethodCallMutator(t *testing.T) {
	build := func(registry *apextype.Registry) []Mutator {
		return []Mutator{NewNonVoidMethodCallMutator(registry)}
	}
	mutate := mutateWith(classAndSObjectMatchers(nil), build)
	// mutateWithSchema is the run with a schema provider, which upstream
	// pairs with an sObject matcher of Account.
	mutateWithSchema := func(schema apextype.SchemaProvider) mutateFunc {
		return mutateWith(classAndSObjectMatchers(schema, "Account"), build)
	}
	runCases(t, []mutationCase{
		{
			name: "variable declarations with method calls: should mutate Integer variable declaration with method call",
			code: `
        public class TestClass {
          public void test() {
            Integer x = getValue();
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "0"), nameAt(0, "NonVoidMethodCallMutator")},
		},
		{
			name: "variable declarations with method calls: should not mutate a declaration that has no initializer",
			code: `
        public class TestClass {
          public void test() {
            Integer x;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "variable declarations with method calls: should mutate String variable declaration with method call",
			code: `
        public class TestClass {
          public void test() {
            String s = getName();
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "''")},
		},
		{
			name: "variable declarations with method calls: should mutate Boolean variable declaration with method call",
			code: `
        public class TestClass {
          public void test() {
            Boolean b = isValid();
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "false")},
		},
		{
			name: "variable declarations with method calls: should mutate List variable declaration with method call",
			code: `
        public class TestClass {
          public void test() {
            List<String> items = getItems();
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "new List<String>()")},
		},
		{
			name: "variable declarations with method calls: should mutate custom class variable declaration with method call",
			code: `
        public class TestClass {
          public void test() {
            Account acc = getAccount();
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "null")},
		},
		{
			name: "variable declarations with method calls: should handle dot expression method calls",
			code: `
        public class TestClass {
          public void test() {
            Integer count = helper.getCount();
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "0")},
		},
		{
			name: "variable declarations with method calls: should handle chained method calls",
			code: `
        public class TestClass {
          public void test() {
            String name = obj.getInner().getName();
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "''")},
		},
		{
			name: "assignment expressions with method calls: should mutate assignment to local variable",
			code: `
        public class TestClass {
          public void test() {
            Integer x;
            x = getValue();
          }
        }
      `,
			covered: []int{4, 5},
			mutate:  mutate,
			checks:  []check{named("NonVoidMethodCallMutator", count(1), replacementAt(0, "0"))},
		},
		{
			name: "assignment expressions with method calls: should mutate assignment to class field",
			code: `
        public class TestClass {
          private String myField;

          public void test() {
            myField = getName();
          }
        }
      `,
			covered: []int{6},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "''")},
		},
		{
			name: "SObject field assignments: should mutate SObject String field assignment",
			code: `
        public class TestClass {
          public void test() {
            Account acc = new Account();
            acc.Name = getName();
          }
        }
      `,
			covered: []int{4, 5},
			mutate:  mutateWithSchema(fieldSchema{"account.name": apextype.String}),
			checks:  []check{named("NonVoidMethodCallMutator", replacementCount("''", 1))},
		},
		{
			name: "SObject field assignments: should mutate SObject Integer field assignment",
			code: `
        public class TestClass {
          public void test() {
            Account acc = new Account();
            acc.NumberOfEmployees = getCount();
          }
        }
      `,
			covered: []int{4, 5},
			mutate:  mutateWithSchema(fieldSchema{"account.numberofemployees": apextype.Integer}),
			checks:  []check{named("NonVoidMethodCallMutator", replacementCount("0", 1))},
		},
		{
			name: "should NOT mutate: should NOT mutate constructor calls",
			code: `
        public class TestClass {
          public void test() {
            Account acc = new Account();
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "should NOT mutate: should NOT mutate literal assignments",
			code: `
        public class TestClass {
          public void test() {
            Integer x = 42;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "should NOT mutate: should NOT mutate void method calls",
			code: `
        public class TestClass {
          public void test() {
            doSomething();
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{named("NonVoidMethodCallMutator", count(0))},
		},
		{
			name: "should NOT mutate: should NOT mutate lines not covered",
			code: `
        public class TestClass {
          public void test() {
            Integer x = getValue();
          }
        }
      `,
			covered: []int{5},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "multiple method calls: should mutate multiple declarations",
			code: `
        public class TestClass {
          public void test() {
            Integer x = getValue();
            String s = getName();
            Boolean b = isValid();
          }
        }
      `,
			covered: []int{4, 5, 6},
			mutate:  mutate,
			checks:  []check{count(3), sorted("0", "''", "false")},
		},
		{
			name: "mutation application: should produce valid mutated code",
			code: `public class TestClass {
  public void test() {
    Integer x = getValue();
  }
}`,
			covered: []int{3},
			mutate:  mutate,
			checks:  []check{count(1), appliedAt(0, has("Integer x = 0"), lacks("getValue()"))},
		},
	})
}
