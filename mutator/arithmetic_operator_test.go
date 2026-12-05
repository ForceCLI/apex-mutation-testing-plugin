package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/arithmeticOperatorMutator.integration.test.ts.
func TestArithmeticOperatorMutator(t *testing.T) {
	plain := mutateWith(nil, func(*apextype.Registry) []Mutator {
		return []Mutator{NewArithmeticOperatorMutator(nil)}
	})
	build := func(registry *apextype.Registry) []Mutator {
		return []Mutator{NewArithmeticOperatorMutator(registry)}
	}
	typeAware := mutateWith(classAndSObjectMatchers(nil), build)
	// typeAwareWith is the type-aware run with a schema provider, which
	// upstream pairs with an sObject matcher of Account.
	typeAwareWith := func(schema apextype.SchemaProvider) mutateFunc {
		return mutateWith(classAndSObjectMatchers(schema, "Account"), build)
	}
	nameOnly := fieldSchema{"account.name": apextype.String}
	nameAndEmployees := fieldSchema{
		"account.numberofemployees": apextype.Integer,
		"account.name":              apextype.String,
	}
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with addition operator: Then should generate mutations replacing addition with other operators",
			code: `
        public class TestClass {
          public Integer test() {
            return a + b;
          }
        }
      `,
			covered: []int{4},
			mutate:  plain,
			checks: []check{
				count(3),
				replacementAt(0, "-"),
				replacementAt(1, "*"),
				replacementAt(2, "/"),
				nameAt(0, "ArithmeticOperatorMutator"),
			},
		},
		{
			name: "Given Apex code with subtraction operator: Then should generate mutations replacing subtraction with other operators",
			code: `
        public class TestClass {
          public Integer test() {
            return a - b;
          }
        }
      `,
			covered: []int{4},
			mutate:  plain,
			checks:  []check{count(3), contains("+", "*", "/")},
		},
		{
			name: "Given Apex code with multiplication operator: Then should generate mutations replacing multiplication with other operators",
			code: `
        public class TestClass {
          public Integer test() {
            return a * b;
          }
        }
      `,
			covered: []int{4},
			mutate:  plain,
			checks:  []check{count(3), contains("+", "-", "/")},
		},
		{
			name: "Given Apex code with division operator: Then should generate mutations replacing division with other operators",
			code: `
        public class TestClass {
          public Integer test() {
            return a / b;
          }
        }
      `,
			covered: []int{4},
			mutate:  plain,
			checks:  []check{count(3), contains("+", "-", "*")},
		},
		{
			name: "Given Apex code with arithmetic on uncovered lines: Then should not generate mutations",
			code: `
        public class TestClass {
          public Integer test() {
            return a + b;
          }
        }
      `,
			covered: []int{5},
			mutate:  plain,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with arithmetic in assignment: Then should generate mutations for the arithmetic operator",
			code: `
        public class TestClass {
          public void test() {
            Integer result = x * y;
          }
        }
      `,
			covered: []int{4},
			mutate:  plain,
			checks:  []check{count(3), contains("+", "-", "/")},
		},
		{
			name: "Given Apex code with multiple arithmetic operators: Then should generate mutations for each operator",
			code: `
        public class TestClass {
          public Integer test() {
            return a + b - c;
          }
        }
      `,
			covered: []int{4},
			mutate:  plain,
			checks:  []check{count(6)},
		},
		{
			name: "Given type-aware parsing with string concatenation: Then should suppress + mutations for string literal concatenation",
			code: `
        public class TestClass {
          public String test() {
            return 'hello' + 'world';
          }
        }
      `,
			covered: []int{4},
			mutate:  typeAware,
			checks:  []check{count(0)},
		},
		{
			name: "Given type-aware parsing with string concatenation: Then should suppress + mutations for String variable concatenation",
			code: `
        public class TestClass {
          public String test() {
            String a = 'x';
            String b = 'y';
            return a + b;
          }
        }
      `,
			covered: []int{4, 5, 6},
			mutate:  typeAware,
			checks:  []check{count(0)},
		},
		{
			name: "Given type-aware parsing with string concatenation: Then should suppress + mutations for mixed string literal concatenation",
			code: `
        public class TestClass {
          public String test() {
            Integer count = 5;
            return count + ' items';
          }
        }
      `,
			covered: []int{4, 5},
			mutate:  typeAware,
			checks:  []check{count(0)},
		},
		{
			name: "Given type-aware parsing with string concatenation: Then should suppress + mutations for String method parameter concatenation",
			code: `
        public class TestClass {
          public String test(String param) {
            return param + 'suffix';
          }
        }
      `,
			covered: []int{4},
			mutate:  typeAware,
			checks:  []check{count(0)},
		},
		{
			name: "Given type-aware parsing with string concatenation: Then should suppress + mutations for String field concatenation",
			code: `
        public class TestClass {
          String label;
          public String test() {
            return label + 'suffix';
          }
        }
      `,
			covered: []int{5},
			mutate:  typeAware,
			checks:  []check{count(0)},
		},
		{
			name: "Given type-aware parsing with string concatenation: Then should suppress + mutations for String method call return concatenation",
			code: `
        public class TestClass {
          public String getString() {
            return 'hello';
          }
          public String test() {
            return getString() + 'x';
          }
        }
      `,
			covered: []int{7},
			mutate:  typeAware,
			checks:  []check{count(0)},
		},
		{
			name: "Given type-aware parsing with field access concatenation: Then should suppress + mutations for field access on SObject (acc.Name + 5)",
			code: `
        public class TestClass {
          public String test() {
            Account acc = new Account();
            return acc.Name + 5;
          }
        }
      `,
			covered: []int{4, 5},
			mutate:  typeAwareWith(nameOnly),
			checks:  []check{count(0)},
		},
		{
			name: "Given type-aware parsing with field access concatenation: Then should suppress all + mutations for chained string concatenation (acc.Name + literal + var + literal)",
			code: `
        public class TestClass {
          public String test() {
            Account acc = new Account();
            Integer count = 3;
            String result = acc.Name + ' has ' + count + ' related records';
            return result;
          }
        }
      `,
			covered: []int{4, 5, 6, 7},
			mutate:  typeAwareWith(nameOnly),
			checks:  []check{count(0)},
		},
		{
			name: "Given type-aware parsing with field access concatenation: Then should generate mutations for numeric sObject field (acc.NumberOfEmployees + 1)",
			code: `
        public class TestClass {
          public Integer test() {
            Account acc = new Account();
            return acc.NumberOfEmployees + 1;
          }
        }
      `,
			covered: []int{4, 5},
			mutate:  typeAwareWith(nameAndEmployees),
			checks:  []check{named("ArithmeticOperatorMutator", count(3))},
		},
		{
			name: "Given type-aware parsing with field access concatenation: Then should suppress + mutations for non-numeric sObject field (acc.Name + 5)",
			code: `
        public class TestClass {
          public String test() {
            Account acc = new Account();
            return acc.Name + 5;
          }
        }
      `,
			covered: []int{4, 5},
			mutate:  typeAwareWith(nameAndEmployees),
			checks:  []check{count(0)},
		},
		{
			name: "Given type-aware parsing with numeric addition: Then should generate mutations for Integer variable addition",
			code: `
        public class TestClass {
          public Integer test() {
            Integer a = 1;
            Integer b = 2;
            return a + b;
          }
        }
      `,
			covered: []int{4, 5, 6},
			mutate:  typeAware,
			checks:  []check{count(3)},
		},
		{
			name: "Given type-aware parsing with numeric addition: Then should generate mutations for numeric literal addition",
			code: `
        public class TestClass {
          public Integer test() {
            return 1 + 2;
          }
        }
      `,
			covered: []int{4},
			mutate:  typeAware,
			checks:  []check{count(3)},
		},
		{
			name: "Given type-aware parsing with non-addition operators: Then should always mutate subtraction regardless of operand types",
			code: `
        public class TestClass {
          public Integer test() {
            return a - b;
          }
        }
      `,
			covered: []int{4},
			mutate:  typeAware,
			checks:  []check{count(3)},
		},
		{
			name: "Given type-aware parsing with non-addition operators: Then should always mutate multiplication regardless of operand types",
			code: `
        public class TestClass {
          public Integer test() {
            return a * b;
          }
        }
      `,
			covered: []int{4},
			mutate:  typeAware,
			checks:  []check{count(3)},
		},
		{
			name: "Given type-aware parsing with non-addition operators: Then should always mutate division regardless of operand types",
			code: `
        public class TestClass {
          public Integer test() {
            return a / b;
          }
        }
      `,
			covered: []int{4},
			mutate:  typeAware,
			checks:  []check{count(3)},
		},
	})
}
