package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/removeIncrementsMutator.integration.test.ts.
func TestRemoveIncrementsMutator(t *testing.T) {
	mutate := mutateWith(nil, func(*apextype.Registry) []Mutator {
		return []Mutator{NewRemoveIncrementsMutator()}
	})
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with post-increment: Then should generate mutation removing the increment",
			code: `
        public class TestClass {
          public void test() {
            i++;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "i"), nameAt(0, "RemoveIncrementsMutator")},
		},
		{
			name: "Given Apex code with post-decrement: Then should generate mutation removing the decrement",
			code: `
        public class TestClass {
          public void test() {
            j--;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "j")},
		},
		{
			name: "Given Apex code with pre-increment: Then should generate mutation removing the increment",
			code: `
        public class TestClass {
          public void test() {
            ++i;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "i")},
		},
		{
			name: "Given Apex code with pre-decrement: Then should generate mutation removing the decrement",
			code: `
        public class TestClass {
          public void test() {
            --j;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "j")},
		},
		{
			name: "Given Apex code with multiple increment operations: Then should generate mutations for each operation",
			code: `
        public class TestClass {
          public void test() {
            i++;
            j--;
            ++k;
            --m;
          }
        }
      `,
			covered: []int{4, 5, 6, 7},
			mutate:  mutate,
			checks:  []check{count(4), replacementAt(0, "i"), replacementAt(1, "j"), replacementAt(2, "k"), replacementAt(3, "m")},
		},
		{
			name: "Given Apex code with increment in for loop: Then should generate mutation for the increment",
			code: `
        public class TestClass {
          public void test() {
            for (Integer i = 0; i < 10; i++) {
              System.debug(i);
            }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "i")},
		},
		{
			name: "Given Apex code with unary minus (not increment): Then should not generate mutations",
			code: `
        public class TestClass {
          public void test() {
            Integer x = -5;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with increment on uncovered lines: Then should not generate mutations",
			code: `
        public class TestClass {
          public void test() {
            i++;
          }
        }
      `,
			covered: []int{5},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with increment in expression: Then should generate mutation for increment used in assignment",
			code: `
        public class TestClass {
          public void test() {
            Integer x = i++;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "i")},
		},
		{
			name: "Given Apex code with post-increment in return statement (return i++): Then should NOT generate mutations — return i++ is always equivalent to return i",
			code: `
        public class TestClass {
          public Integer test() {
            return i++;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with pre-increment in return statement (return ++i): Then should generate mutation — return ++i is NOT equivalent to return i",
			code: `
        public class TestClass {
          public Integer test() {
            return ++i;
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "i")},
		},
	})
}
