package mutator

import (
	"strings"
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// Transcribed from test/integration/experimentalSwitchMutator.integration.test.ts.
func TestExperimentalSwitchMutator(t *testing.T) {
	mutate := mutateWith(nil, func(*apextype.Registry) []Mutator {
		return []Mutator{NewExperimentalSwitchMutator()}
	})
	runCases(t, []mutationCase{
		{
			name: "Given two when-clauses that sit on a single line: Then the atomic swap mutation is still generated",
			code: `
        public class TestClass {
          public void test(Integer value) {
            switch on value { when 1 { handle1(); } when 2 { handle2(); } }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks: []check{
				atLeast(1),
				some(`with a replacement that includes "when 2"`, func(m *Mutation) bool {
					return strings.Contains(m.Replacement, "when 2")
				}),
			},
		},
		{
			name: "Given Apex code with switch statement with multiple cases and else: Then should generate all experimental mutations",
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
			covered: []int{4, 5, 6, 7, 8, 9, 10},
			mutate:  mutate,
			checks: []check{
				count(3),
				first("that removes the else clause", func(m *Mutation) bool { return m.Replacement == "" },
					func(t *testing.T, m *Mutation) {
						if !strings.Contains(m.Text, "whenelse") {
							t.Errorf("text = %q, want it to contain %q", m.Text, "whenelse")
						}
					}),
				first("that duplicates the first block into the else clause", func(m *Mutation) bool { return m.Replacement == "{handle1();}" },
					func(t *testing.T, m *Mutation) {
						if m.Text != "{handleDefault();}" {
							t.Errorf("text = %q, want %q", m.Text, "{handleDefault();}")
						}
					}),
				first("that exchanges both when clauses", func(m *Mutation) bool {
					return strings.Contains(m.Text, "when1") &&
						strings.Contains(m.Text, "when2") &&
						strings.Contains(m.Replacement, "when 2") &&
						strings.Contains(m.Replacement, "when 1")
				}, nil),
			},
		},
		{
			name: "Given Apex code with switch statement without else: Then should only generate atomic swap mutation",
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
            }
          }
        }
      `,
			covered: []int{4, 5, 6, 7, 8, 9, 10},
			mutate:  mutate,
			checks: []check{
				count(1),
				every("a mutation with a replacement", func(m *Mutation) bool { return m.Replacement != "" }),
				textContainsAt(0, "when1"),
				textContainsAt(0, "when2"),
			},
		},
		{
			name: "Given Apex code with switch on SObject type: Then should generate atomic swap mutation for type cases",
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
			covered: []int{4, 5, 6, 7, 8, 9, 10},
			mutate:  mutate,
			checks: []check{
				count(3),
				first("that exchanges both type declarations", func(m *Mutation) bool {
					return strings.Contains(m.Text, "Accountacc") && strings.Contains(m.Text, "Contactcon")
				}, nil),
			},
		},
		{
			name: "Given Apex code with switch statement with three non-else cases: Then should generate two atomic swap mutations (for adjacent pairs)",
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
              when 3 {
                handle3();
              }
            }
          }
        }
      `,
			covered: []int{4, 5, 6, 7, 8, 9, 10, 11, 12, 13},
			mutate:  mutate,
			checks: []check{
				count(2),
				first("that exchanges cases 1 and 2", func(m *Mutation) bool {
					return strings.Contains(m.Text, "when1") &&
						strings.Contains(m.Text, "when2") &&
						!strings.Contains(m.Text, "when3")
				}, nil),
				first("that exchanges cases 2 and 3", func(m *Mutation) bool {
					return strings.Contains(m.Text, "when2") &&
						strings.Contains(m.Text, "when3") &&
						!strings.Contains(m.Replacement, "when1")
				}, nil),
			},
		},
		{
			name: "Given Apex code with switch line covered but when-clauses uncovered: Then does not generate the atomic swap mutation (span uncovered)",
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
            }
          }
        }
      `,
			covered: []int{4},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
		{
			name: "Given Apex code with switch on uncovered line: Then should not generate mutations",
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
            }
          }
        }
      `,
			covered: []int{10},
			mutate:  mutate,
			checks:  []check{count(0)},
		},
	})
}
