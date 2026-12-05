package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/nakedReceiverMutator.integration.test.ts.
func TestNakedReceiverMutator(t *testing.T) {
	typeAware := mutateWith(classMatcher, func(registry *apextype.Registry) []Mutator {
		return []Mutator{NewNakedReceiverMutator(registry)}
	})
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with dot expression where receiver type matches return type: Then should generate mutation replacing expression with receiver",
			code: `
        public class TestClass {
          public String toUpperCase() { return ''; }
          public void test() {
            String s = 'hello';
            String result = s.toUpperCase();
          }
        }
      `,
			covered: []int{6},
			mutate:  typeAware,
			checks:  []check{named("NakedReceiverMutator", count(1), replacementAt(0, "s"))},
		},
		{
			name: "Given Apex code with dot expression where types do not match: Then should NOT generate mutations",
			code: `
        public class TestClass {
          public String toString() { return ''; }
          public void test() {
            Integer num = 5;
            String result = num.toString();
          }
        }
      `,
			covered: []int{6},
			mutate:  typeAware,
			checks:  []check{named("NakedReceiverMutator", count(0))},
		},
		{
			name: "Given Apex code with dot expression on uncovered line: Then should not generate mutations",
			code: `
        public class TestClass {
          public String toUpperCase() { return ''; }
          public void test() {
            String s = 'hello';
            String result = s.toUpperCase();
          }
        }
      `,
			covered: []int{4},
			mutate:  typeAware,
			checks:  []check{named("NakedReceiverMutator", count(0))},
		},
	})
}
