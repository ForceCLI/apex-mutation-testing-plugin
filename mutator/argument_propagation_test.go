package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/argumentPropagationMutator.integration.test.ts.
func TestArgumentPropagationMutator(t *testing.T) {
	typeAware := mutateWith(classMatcher, func(registry *apextype.Registry) []Mutator {
		return []Mutator{NewArgumentPropagationMutator(registry)}
	})
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with method call having matching-type argument: Then should generate mutation replacing call with argument",
			code: `
        public class TestClass {
          public String process(String s) { return s; }
          public void test() {
            String input = 'hello';
            String result = process(input);
          }
        }
      `,
			covered: []int{6},
			mutate:  typeAware,
			checks:  []check{named("ArgumentPropagationMutator", count(1), replacementAt(0, "input"))},
		},
		{
			name: "Given Apex code with method not in class: Then should NOT generate mutations for unknown methods",
			code: `
        public class TestClass {
          public void test() {
            String result = unknownMethod('hello');
          }
        }
      `,
			covered: []int{4},
			mutate:  typeAware,
			checks:  []check{named("ArgumentPropagationMutator", count(0))},
		},
		{
			name: "Given Apex code with method call on uncovered line: Then should not generate mutations",
			code: `
        public class TestClass {
          public String process(String s) { return s; }
          public void test() {
            String result = process('hello');
          }
        }
      `,
			covered: []int{3},
			mutate:  typeAware,
			checks:  []check{named("ArgumentPropagationMutator", count(0))},
		},
	})
}
