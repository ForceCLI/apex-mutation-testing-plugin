package mutator

import (
	"slices"
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/boundaryConditionMutator.integration.test.ts.
func TestBoundaryConditionMutator(t *testing.T) {
	build := func(*apextype.Registry) []Mutator { return []Mutator{NewBoundaryConditionMutator()} }
	cases := []struct {
		name    string
		code    string
		covered []int
		want    []string
	}{
		{
			name: "less than becomes less than or equal",
			code: `
        public class TestClass {
          public void test() {
            if (a < b) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{4},
			want:    []string{"<="},
		},
		{
			name: "greater than or equal becomes greater than",
			code: `
        public class TestClass {
          public void test() {
            if (x >= y) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{4},
			want:    []string{">"},
		},
		{
			name: "boundary operators on uncovered lines yield no mutations",
			code: `
        public class TestClass {
          public void test() {
            if (a < b) {
              doSomething();
            }
          }
        }
      `,
			covered: []int{5},
			want:    nil,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mutations := mutate(t, c.code, lines(c.covered...), nil, build)
			if got := replacements(mutations); !slices.Equal(got, c.want) {
				t.Fatalf("replacements = %q, want %q", got, c.want)
			}
			for _, mutation := range mutations {
				if mutation.Name != "BoundaryConditionMutator" {
					t.Errorf("name = %q", mutation.Name)
				}
			}
		})
	}
}
