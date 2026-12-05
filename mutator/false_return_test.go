package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/falseReturnMutator.integration.test.ts.
func TestFalseReturnMutator(t *testing.T) {
	mutate := mutateWith(classAndSObjectMatchers(nil, "Account"), func(registry *apextype.Registry) []Mutator {
		return []Mutator{NewFalseReturnMutator(registry)}
	})
	runCases(t, []mutationCase{
		{
			name: `should create mutations for "true" boolean return values`,
			code: `
          public class TestClass {
            public static Boolean isPositive(Integer value) {
              return true;
            }
          }
        `,
			covered: []int{4},
			mutate:  mutate,
			checks: []check{named("FalseReturnMutator",
				atLeast(1),
				replacementAt(0, "false"),
				appliedAt(0, has("return false;"), lacks("return true;")),
			)},
		},
		{
			name: "should create mutations for complex boolean expressions",
			code: `
          public class TestClass {
            public static Boolean checkValue(Integer value) {
              return value > 0;
            }
          }
        `,
			covered: []int{4},
			mutate:  mutate,
			checks: []check{named("FalseReturnMutator",
				atLeast(1),
				replacementAt(0, "false"),
				appliedAt(0, has("return false;"), lacks("return value > 0;")),
			)},
		},
		{
			name: `should not create mutations for "false" boolean returns`,
			code: `
          public class TestClass {
            public static Boolean isInvalid(Integer value) {
              return false;
            }
          }
        `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{named("FalseReturnMutator", count(0))},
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
			checks: []check{named("FalseReturnMutator",
				count(1),
				appliedAt(0, has("return false;"), lacks("return true;")),
			)},
		},
	})
}
