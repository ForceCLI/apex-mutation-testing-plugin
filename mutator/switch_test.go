package mutator

import (
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/switchMutator.integration.test.ts.
func TestSwitchMutator(t *testing.T) {
	mutate := mutateWith(nil, func(*apextype.Registry) []Mutator {
		return []Mutator{NewSwitchMutator()}
	})
	emptiesBlock := every(`an empty block by "SwitchMutator"`, func(m *Mutation) bool {
		return m.Replacement == "{}" && m.Name == "SwitchMutator"
	})
	runCases(t, []mutationCase{
		{
			name: "Given Apex code with switch statement with multiple cases: Then should generate mutations for each when clause",
			code: `
        public class TestClass {
          public void test(Integer value) {
            switch on value {
              when 1 {
                handle1();
              }
              when 2 {
                handle2();
              }
              when else {
                handleDefault();
              }
            }
          }
        }
      `,
			covered: []int{5, 8, 11},
			mutate:  mutate,
			checks:  []check{count(3), emptiesBlock},
		},
		{
			name: "Given Apex code with switch statement with single case: Then should generate mutation for the case",
			code: `
        public class TestClass {
          public void test(Integer value) {
            switch on value {
              when 1 {
                doSomething();
              }
            }
          }
        }
      `,
			covered: []int{5},
			mutate:  mutate,
			checks:  []check{count(1), replacementAt(0, "{}")},
		},
		{
			name: "Given Apex code with switch on SObject type: Then should generate mutations for type cases",
			code: `
        public class TestClass {
          public void test(SObject obj) {
            switch on obj {
              when Account acc {
                handleAccount(acc);
              }
              when Contact con {
                handleContact(con);
              }
              when else {
                handleOther();
              }
            }
          }
        }
      `,
			covered: []int{5, 8, 11},
			mutate:  mutate,
			checks:  []check{count(3)},
		},
		{
			name: "Given Apex code with switch statement on uncovered lines: Then should not generate mutations",
			code: `
        public class TestClass {
          public void test(Integer value) {
            switch on value {
              when 1 {
                handle1();
              }
            }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with switch on enum: Then should generate mutations for enum cases",
			code: `
        public class TestClass {
          public enum Status { ACTIVE, INACTIVE }
          public void test(Status s) {
            switch on s {
              when ACTIVE {
                handleActive();
              }
              when INACTIVE {
                handleInactive();
              }
            }
          }
        }
      `,
			covered: []int{6, 9},
			mutate:  mutate,
			checks:  []check{count(2)},
		},
	})
}
