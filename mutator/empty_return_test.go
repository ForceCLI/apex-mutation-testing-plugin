package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/emptyReturnMutator.integration.test.ts.
func TestEmptyReturnMutator(t *testing.T) {
	mutate := mutateWith(classAndSObjectMatchers(nil), func(registry *apextype.Registry) []Mutator {
		return []Mutator{NewEmptyReturnMutator(registry)}
	})
	cases := []mutationCase{
		{
			name: "should create mutations for non-empty integer return values",
			code: `
          public class TestClass {
            public static Integer getValue() {
              return 42;
            }
          }
        `,
			covered: []int{4},
			mutate:  mutate,
			checks: []check{named("EmptyReturnMutator",
				atLeast(1),
				replacementAt(0, "0"),
				appliedAt(0, has("return 0;"), lacks("return 42;")),
			)},
		},
	}
	// each adds one case per return value, as upstream's it.each does.
	type returnValue struct{ value, description string }
	each := func(describe string, code func(value string) string, values []returnValue, checks ...check) {
		for _, v := range values {
			cases = append(cases, mutationCase{
				name:    describe + ": Given " + v.description + " as return value",
				code:    code(v.value),
				covered: []int{4},
				mutate:  mutate,
				checks:  []check{named("EmptyReturnMutator", checks...)},
			})
		}
	}
	each("Given Double return type with non-empty values, When mutating, Then creates mutation with 0.0",
		func(value string) string {
			return `
          public class TestClass {
            public static Double getValue() {
              return ` + value + `;
            }
          }
        `
		},
		[]returnValue{{"3.14", "decimal literal"}, {"total", "variable"}},
		atLeast(1), replacementAt(0, "0.0"))
	each("Given Double return type with zero values, When mutating, Then skips mutation",
		func(value string) string {
			return `
          public class TestClass {
            public static Double getValue() {
              return ` + value + `;
            }
          }
        `
		},
		[]returnValue{{"0", "integer zero"}, {"0.0", "exact zero float"}, {"0.00", "multi-zero float"}, {"0.000", "triple-zero float"}},
		count(0))
	each("Given Decimal return type with non-empty values, When mutating, Then creates mutation with 0.0",
		func(value string) string {
			return `
          public class TestClass {
            public static Decimal getValue() {
              return ` + value + `;
            }
          }
        `
		},
		[]returnValue{{"99.99", "decimal literal"}, {"amount", "variable"}},
		atLeast(1), replacementAt(0, "0.0"))
	each("Given Decimal return type with zero values, When mutating, Then skips mutation",
		func(value string) string {
			return `
          public class TestClass {
            public static Decimal getValue() {
              return ` + value + `;
            }
          }
        `
		},
		[]returnValue{{"0", "integer zero"}, {"0.0", "exact zero float"}, {"0.00", "multi-zero float"}},
		count(0))
	cases = append(cases,
		mutationCase{
			name: "Given Long return type with zero integer value, When mutating, Then skips mutation",
			code: `
        public class TestClass {
          public static Long getValue() {
            return 0;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{named("EmptyReturnMutator", count(0))},
		},
		mutationCase{
			name: "Given Integer return type with non-zero value, When mutating, Then creates mutation with 0",
			code: `
        public class TestClass {
          public static Integer getValue() {
            return 5;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{named("EmptyReturnMutator", atLeast(1), replacementAt(0, "0"))},
		},
	)
	runCases(t, cases)
}
