package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/trueReturnMutator.integration.test.ts.
func TestTrueReturnMutator(t *testing.T) {
	mutate := mutateWith(classAndSObjectMatchers(nil, "Account"), func(registry *apextype.Registry) []Mutator {
		return []Mutator{NewTrueReturnMutator(registry)}
	})
	// Upstream asserts on the mutated source of the ternary case only when
	// a mutation is generated.
	appliedWhenPresent := func(t *testing.T, o outcome) {
		if len(o.mutations) > 0 {
			appliedAt(0, has("true"))(t, o)
		}
	}
	runCases(t, []mutationCase{
		{
			name: `should create mutations for "false" boolean return values`,
			code: `
          public class TestClass {
            public static Boolean isNegative(Integer value) {
              return false;
            }
          }
        `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{named("TrueReturnMutator", atLeast(1), replacementAt(0, "true"), appliedAt(0, has("return true;"), lacks("return false;")))},
		},
		{
			name: "should create mutations for complex boolean expressions",
			code: `
          public class TestClass {
            public static Boolean checkValue(Integer value) {
              return value < 0;
            }
          }
        `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{named("TrueReturnMutator", atLeast(1), replacementAt(0, "true"), appliedAt(0, has("return true;"), lacks("return value < 0;")))},
		},
		{
			name: `should not create mutations for "true" boolean returns`,
			code: `
          public class TestClass {
            public static Boolean isValid(Integer value) {
              return true;
            }
          }
        `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{named("TrueReturnMutator", count(0))},
		},
		{
			name: "should handle if-else statements with boolean returns",
			code: `
          public class TestClass {
            public static Boolean isAdult(Integer age) {
              if (age >= 18) {
                return true;
              } else {
                return false;
              }
            }
          }
        `,
			covered: []int{4, 5, 6, 7},
			mutate:  mutate,
			checks:  []check{named("TrueReturnMutator", count(1), appliedAt(0, has("return true;"), lacks("return false;")))},
		},
		{
			name: "should handle ternary expressions with boolean returns",
			code: `
          public class TestClass {
            public static Boolean hasPermissions(String role, Boolean isAdmin) {
              return isAdmin ? true : false;
            }
          }
        `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{named("TrueReturnMutator", atLeast(0), appliedWhenPresent)},
		},
		{
			name: "should handle logical expressions with boolean returns",
			code: `
          public class TestClass {
            public static Boolean isValidRecord(Account acc) {
              return acc != null && acc.Name != null;
            }
          }
        `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{named("TrueReturnMutator", atLeast(1), appliedAt(0, has("return true;"), lacks("acc != null && acc.Name != null")))},
		},
	})
}
