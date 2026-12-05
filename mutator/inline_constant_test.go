package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/inlineConstantMutator.integration.test.ts.
func TestInlineConstantMutator(t *testing.T) {
	// with returns a run whose mutator has the given registry, whatever
	// the declarations of the class are.
	with := func(registry *apextype.Registry) mutateFunc {
		return mutateWith(nil, func(*apextype.Registry) []Mutator {
			return []Mutator{NewInlineConstantMutator(registry)}
		})
	}
	plain := with(nil)
	empty := func() mutateFunc { return with(apextype.NewRegistry(nil, nil, nil, nil)) }
	runCases(t, []mutationCase{
		{
			name: "when mutating integer literals: should create CRCR mutations and produce valid mutated source",
			code: `
          public class TestClass {
            public static Integer getAnswer() {
              return 42;
            }
          }
        `,
			covered: []int{4},
			mutate:  plain,
			checks: []check{named("InlineConstantMutator",
				count(5),
				appliedFor("0", has("return 0;"), lacks("return 42;")),
			)},
		},
		{
			name: "when mutating long literals: should create CRCR mutations with L suffix and produce valid mutated source",
			code: `
          public class TestClass {
            public static Long getBigNumber() {
              return 42L;
            }
          }
        `,
			covered: []int{4},
			mutate:  plain,
			checks: []check{named("InlineConstantMutator",
				count(5),
				appliedFor("0L", has("return 0L;"), lacks("return 42L;")),
			)},
		},
		{
			name: "when mutating number literals: should create CRCR mutations with decimal and produce valid mutated source",
			code: `
          public class TestClass {
            public static Double getPi() {
              return 3.14;
            }
          }
        `,
			covered: []int{4},
			mutate:  plain,
			checks: []check{named("InlineConstantMutator",
				count(5),
				appliedFor("0.0", has("return 0.0;"), lacks("return 3.14;")),
			)},
		},
		{
			name: "when mutating null literal in local variable declaration: should replace null with type-appropriate default",
			code: `
          public class TestClass {
            public static void doWork() {
              Integer x = null;
            }
          }
        `,
			covered: []int{4},
			mutate:  empty(),
			checks: []check{named("InlineConstantMutator",
				count(1),
				replacementAt(0, "0"),
				appliedAt(0, has("Integer x = 0;"), lacks("Integer x = null;")),
			)},
		},
		{
			name: "when mutating string literals: should replace non-empty string with empty and produce valid mutated source",
			code: `
          public class TestClass {
            public static String greet() {
              return 'Hello World';
            }
          }
        `,
			covered: []int{4},
			mutate:  plain,
			checks: []check{named("InlineConstantMutator",
				count(1),
				replacementAt(0, "''"),
				appliedAt(0, has("return '';"), lacks("return 'Hello World';")),
			)},
		},
		{
			name: "when mutating boolean literals: should flip true to false and produce valid mutated source",
			code: `
          public class TestClass {
            public static Boolean isEnabled() {
              return true;
            }
          }
        `,
			covered: []int{4},
			mutate:  plain,
			checks: []check{named("InlineConstantMutator",
				count(1),
				replacementAt(0, "false"),
				appliedAt(0, has("return false;"), lacks("return true;")),
			)},
		},
		{
			name: "when mutating multiple literals in one class: should create mutations for all literals on covered lines",
			code: `
          public class TestClass {
            public static void doWork() {
              Integer count = 10;
              String name = 'test';
              Boolean active = true;
            }
          }
        `,
			covered: []int{4, 5, 6},
			mutate:  plain,
			checks:  []check{count(7)},
		},
		{
			name: "when mutating null literal in return statement with TypeRegistry: should replace null with type-appropriate default and produce valid mutated source",
			code: `
          public class TestClass {
            public static Integer getVal() {
              return null;
            }
          }
        `,
			covered: []int{4},
			mutate: with(apextype.NewRegistry(map[string]apextype.Method{
				"getVal": {ReturnType: "Integer", StartLine: 3, EndLine: 5, Type: apextype.Integer},
			}, nil, nil, nil)),
			checks: []check{named("InlineConstantMutator",
				count(1),
				replacementAt(0, "0"),
				appliedAt(0, has("return 0;"), lacks("return null;")),
			)},
		},
		{
			name: "when mutating null literal in final local variable declaration: should replace null with type-appropriate default despite final modifier",
			code: `
          public class TestClass {
            public static void doWork() {
              final Integer result = null;
            }
          }
        `,
			covered: []int{4},
			mutate:  empty(),
			checks: []check{named("InlineConstantMutator",
				count(1),
				replacementAt(0, "0"),
				appliedAt(0, has("final Integer result = 0;"), lacks("final Integer result = null;")),
			)},
		},
		{
			name: "when mutating null literal in final field declaration: should replace null with type-appropriate default despite final modifier",
			code: `
          public class TestClass {
            private final String name = null;
          }
        `,
			covered: []int{3},
			mutate:  empty(),
			checks: []check{named("InlineConstantMutator",
				count(1),
				replacementAt(0, "''"),
				appliedAt(0, has("private final String name = '';"), lacks("private final String name = null;")),
			)},
		},
		{
			name: "when mutating null literal in static final field declaration: should replace null with type-appropriate default despite static final modifiers",
			code: `
          public class TestClass {
            private static final Integer COUNT = null;
          }
        `,
			covered: []int{3},
			mutate:  empty(),
			checks: []check{named("InlineConstantMutator",
				count(1),
				replacementAt(0, "0"),
				appliedAt(0, has("private static final Integer COUNT = 0;"), lacks("private static final Integer COUNT = null;")),
			)},
		},
		{
			name: "when literal is on uncovered line: should not create mutations",
			code: `
          public class TestClass {
            public static void doWork() {
              Integer count = 42;
            }
          }
        `,
			covered: []int{99},
			mutate:  plain,
			checks:  []check{count(0)},
		},
	})
}
