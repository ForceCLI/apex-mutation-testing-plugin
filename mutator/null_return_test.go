package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/nullReturnMutator.integration.test.ts.
func TestNullReturnMutator(t *testing.T) {
	build := func(registry *apextype.Registry) []Mutator {
		return []Mutator{NewNullReturnMutator(registry)}
	}
	mutate := mutateWith(classAndSObjectMatchers(nil), build)
	runCases(t, []mutationCase{
		{
			name: "when mutating non-primitive return statements: should create mutations for String return values",
			code: `
          public class TestClass {
            public static String getName() {
              return 'FirstName LastName';
            }
          }
        `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{named("NullReturnMutator", atLeast(1), replacementAt(0, "null"), appliedAt(0, has("return null;"), lacks("return 'FirstName LastName';")))},
		},
		{
			name: "when mutating non-primitive return statements: should create mutations for Object return values",
			code: `
          public class TestClass {
            public static Account getAccount() {
              return new Account(Name = 'Test');
            }
          }
        `,
			covered: []int{4},
			mutate:  mutateWith(classAndSObjectMatchers(nil, "Account"), build),
			checks:  []check{named("NullReturnMutator", atLeast(1), replacementAt(0, "null"), appliedAt(0, has("return null;"), lacks("return new Account")))},
		},
		{
			name: "when mutating non-primitive return statements: should create mutations for List return values",
			code: `
          public class TestClass {
            public static List<Account> getAccounts() {
              return [SELECT Id FROM Account LIMIT 10];
            }
          }
        `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{named("NullReturnMutator", atLeast(1), replacementAt(0, "null"), appliedAt(0, has("return null;"), lacks("return [SELECT")))},
		},
		{
			name: "when mutating primitive return statements: should create mutations for Integer return values",
			code: `
          public class TestClass {
            public static Integer getCount() {
              return 10;
            }
          }
        `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{named("NullReturnMutator", atLeast(1), replacementAt(0, "null"), appliedAt(0, has("return null;"), lacks("return 10;")))},
		},
		{
			name: "when mutating primitive return statements: should create mutations for Boolean return values",
			code: `
          public class TestClass {
            public static Boolean isValid() {
              return true;
            }
          }
        `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{named("NullReturnMutator", atLeast(1), replacementAt(0, "null"), appliedAt(0, has("return null;"), lacks("return true;")))},
		},
		{
			name: "when mutating primitive return statements: should not create mutations for void methods",
			code: `
          public class TestClass {
            public static void processData() {
              System.debug('Processing data');
              return;
            }
          }
        `,
			covered: []int{4, 5},
			mutate:  mutate,
			checks:  []check{named("NullReturnMutator", count(0))},
		},
		{
			name: "when handling already null returns: should not create mutations for already null returns",
			code: `
          public class TestClass {
            public static String getNullString() {
              return null;
            }
          }
        `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{named("NullReturnMutator", count(0))},
		},
	})
}
