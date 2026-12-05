package service

import (
	"reflect"
	"testing"
	"time"
)

// Transcribed from test/unit/service/coverageStrategy.test.ts and
// test/unit/service/timeUtils.test.ts.  Upstream's timeExecution has no
// counterpart in this package.

// assertLineTests checks the lines in the order they were recorded and
// the tests of each line in the order they were added.
func assertLineTests(t *testing.T, got *LineTests, want ...lineCoverage) {
	t.Helper()
	wantLines := []int{}
	for _, entry := range want {
		wantLines = append(wantLines, entry.line)
	}
	gotLines := append([]int{}, got.Lines()...)
	if !reflect.DeepEqual(gotLines, wantLines) {
		t.Fatalf("lines = %v, want %v", gotLines, wantLines)
	}
	for _, entry := range want {
		gotTests := append([]string{}, got.Get(entry.line).IDs()...)
		wantTests := append([]string{}, entry.tests...)
		if !reflect.DeepEqual(gotTests, wantTests) {
			t.Errorf("tests of line %d = %v, want %v", entry.line, gotTests, wantTests)
		}
	}
}

func perTestResult(className, methodName string, coverage ...TestMethodCoverage) TestMethodResult {
	return TestMethodResult{ClassName: className, MethodName: methodName, Coverage: coverage}
}

func TestPerTestCoverageStrategy(t *testing.T) {
	cases := []struct {
		name      string
		className string
		result    TestRunResult
		want      []lineCoverage
	}{
		{
			name:      "covered lines map to the test methods qualified by the test class",
			className: "ApexClass",
			result: TestRunResult{Tests: []TestMethodResult{
				perTestResult("ApexClassTest", "testMethodA",
					TestMethodCoverage{ClassName: "ApexClass", TestMethodName: "testMethodA", CoveredLines: []int{1, 2, 3}},
					TestMethodCoverage{ClassName: "ApexClass", TestMethodName: "testMethodB", CoveredLines: []int{4, 5}},
				),
			}},
			want: []lineCoverage{
				{1, []string{"ApexClassTest.testMethodA"}},
				{2, []string{"ApexClassTest.testMethodA"}},
				{3, []string{"ApexClassTest.testMethodA"}},
				{4, []string{"ApexClassTest.testMethodB"}},
				{5, []string{"ApexClassTest.testMethodB"}},
			},
		},
		{
			name:      "nil tests give no lines",
			className: "ApexClass",
			result:    TestRunResult{Tests: nil},
		},
		{
			name:      "a test with nil coverage gives no lines",
			className: "ApexClass",
			result:    TestRunResult{Tests: []TestMethodResult{perTestResult("ApexClassTest", "testMethod")}},
		},
		{
			name:      "coverage of another class is not used",
			className: "ApexClass",
			result: TestRunResult{Tests: []TestMethodResult{
				perTestResult("ApexClassTest", "testMethod",
					TestMethodCoverage{ClassName: "SomeOtherClass", TestMethodName: "testMethod", CoveredLines: []int{1, 2}},
				),
			}},
		},
		{
			name:      "coverage with nil covered lines gives no lines",
			className: "ApexClass",
			result: TestRunResult{Tests: []TestMethodResult{
				perTestResult("ApexClassTest", "testMethod",
					TestMethodCoverage{ClassName: "ApexClass", TestMethodName: "testMethod", CoveredLines: nil},
				),
			}},
		},
		{
			name:      "two test methods covering the same line are both recorded for it",
			className: "ApexClass",
			result: TestRunResult{Tests: []TestMethodResult{
				perTestResult("ApexClassTest", "testMethodA",
					TestMethodCoverage{ClassName: "ApexClass", TestMethodName: "testMethodA", CoveredLines: []int{1, 2}},
				),
				perTestResult("ApexClassTest", "testMethodB",
					TestMethodCoverage{ClassName: "ApexClass", TestMethodName: "testMethodB", CoveredLines: []int{1, 3}},
				),
			}},
			want: []lineCoverage{
				{1, []string{"ApexClassTest.testMethodA", "ApexClassTest.testMethodB"}},
				{2, []string{"ApexClassTest.testMethodA"}},
				{3, []string{"ApexClassTest.testMethodB"}},
			},
		},
		{
			name:      "empty tests give no lines",
			className: "ApexClass",
			result:    TestRunResult{Tests: []TestMethodResult{}},
		},
		{
			name:      "a class name that differs only in case matches",
			className: "accountService",
			result: TestRunResult{Tests: []TestMethodResult{
				perTestResult("ApexClassTest", "t",
					TestMethodCoverage{ClassName: "AccountService", TestMethodName: "t", CoveredLines: []int{1}},
				),
			}},
			want: []lineCoverage{{1, []string{"ApexClassTest.t"}}},
		},
		{
			name:      "tests of two classes covering the same line are both recorded for it",
			className: "ApexClass",
			result: TestRunResult{Tests: []TestMethodResult{
				perTestResult("FooTest", "testA",
					TestMethodCoverage{ClassName: "ApexClass", TestMethodName: "testA", CoveredLines: []int{1}},
				),
				perTestResult("BarTest", "testB",
					TestMethodCoverage{ClassName: "ApexClass", TestMethodName: "testB", CoveredLines: []int{1}},
				),
			}},
			want: []lineCoverage{{1, []string{"FooTest.testA", "BarTest.testB"}}},
		},
		{
			name:      "methods of the same name on two classes are different tests",
			className: "ApexClass",
			result: TestRunResult{Tests: []TestMethodResult{
				perTestResult("FooTest", "testA",
					TestMethodCoverage{ClassName: "ApexClass", TestMethodName: "testA", CoveredLines: []int{1}},
				),
				perTestResult("BarTest", "testA",
					TestMethodCoverage{ClassName: "ApexClass", TestMethodName: "testA", CoveredLines: []int{2}},
				),
			}},
			want: []lineCoverage{
				{1, []string{"FooTest.testA"}},
				{2, []string{"BarTest.testA"}},
			},
		},
		{
			name:      "a test class with a namespace qualifies with the namespace",
			className: "ApexClass",
			result: TestRunResult{Tests: []TestMethodResult{
				perTestResult("ns.FooTest", "testA",
					TestMethodCoverage{ClassName: "ApexClass", TestMethodName: "testA", CoveredLines: []int{1}},
				),
			}},
			want: []lineCoverage{{1, []string{"ns.FooTest.testA"}}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sut := NewPerTestCoverageStrategy(c.className)

			got := sut.TestMethodsPerLine(&c.result)

			assertLineTests(t, got, c.want...)
		})
	}

	t.Run("the fidelity is per-test", func(t *testing.T) {
		if got := NewPerTestCoverageStrategy("ApexClass").Fidelity(); got != "per-test" {
			t.Errorf("Fidelity() = %q, want %q", got, "per-test")
		}
	})
}

func TestAggregateCoverageStrategy(t *testing.T) {
	cases := []struct {
		name      string
		className string
		result    TestRunResult
		want      []lineCoverage
	}{
		{
			name:      "every test method is recorded for every covered line",
			className: "ApexClass",
			result: TestRunResult{
				Tests: []TestMethodResult{
					perTestResult("ApexClassTest", "testMethodA"),
					perTestResult("ApexClassTest", "testMethodB"),
				},
				ClassCoverage: []ClassCoverage{{ClassName: "ApexClass", CoveredLines: []int{10, 20}}},
			},
			want: []lineCoverage{
				{10, []string{"ApexClassTest.testMethodA", "ApexClassTest.testMethodB"}},
				{20, []string{"ApexClassTest.testMethodA", "ApexClassTest.testMethodB"}},
			},
		},
		{
			name:      "coverage of another class gives no lines",
			className: "ApexClass",
			result: TestRunResult{
				Tests:         []TestMethodResult{perTestResult("ApexClassTest", "testMethodA")},
				ClassCoverage: []ClassCoverage{{ClassName: "SomeOtherClass", CoveredLines: []int{7, 8}}},
			},
		},
		{
			name:      "of the coverage of several classes only that of the class under test is used",
			className: "ApexClass",
			result: TestRunResult{
				Tests: []TestMethodResult{perTestResult("ApexClassTest", "testMethodA")},
				ClassCoverage: []ClassCoverage{
					{ClassName: "SomeOtherClass", CoveredLines: []int{7, 8}},
					{ClassName: "ApexClass", CoveredLines: []int{10}},
				},
			},
			want: []lineCoverage{{10, []string{"ApexClassTest.testMethodA"}}},
		},
		{
			name:      "nil tests give every covered line an empty set",
			className: "ApexClass",
			result: TestRunResult{
				Tests:         nil,
				ClassCoverage: []ClassCoverage{{ClassName: "ApexClass", CoveredLines: []int{10}}},
			},
			want: []lineCoverage{{10, nil}},
		},
		{
			name:      "nil covered lines give no lines",
			className: "ApexClass",
			result: TestRunResult{
				Tests:         []TestMethodResult{perTestResult("ApexClassTest", "testMethodA")},
				ClassCoverage: []ClassCoverage{{ClassName: "ApexClass", CoveredLines: nil}},
			},
		},
		{
			name:      "nil class coverage gives no lines",
			className: "ApexClass",
			result: TestRunResult{
				Tests: []TestMethodResult{perTestResult("ApexClassTest", "testMethodA")},
			},
		},
		{
			name:      "a class name that differs only in case matches",
			className: "accountService",
			result: TestRunResult{
				Tests:         []TestMethodResult{perTestResult("ApexClassTest", "t")},
				ClassCoverage: []ClassCoverage{{ClassName: "AccountService", CoveredLines: []int{10}}},
			},
			want: []lineCoverage{{10, []string{"ApexClassTest.t"}}},
		},
		{
			name:      "tests of two classes are both recorded",
			className: "ApexClass",
			result: TestRunResult{
				Tests: []TestMethodResult{
					perTestResult("FooTest", "testA"),
					perTestResult("BarTest", "testB"),
				},
				ClassCoverage: []ClassCoverage{{ClassName: "ApexClass", CoveredLines: []int{10}}},
			},
			want: []lineCoverage{{10, []string{"FooTest.testA", "BarTest.testB"}}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sut := NewAggregateCoverageStrategy(c.className)

			got := sut.TestMethodsPerLine(&c.result)

			assertLineTests(t, got, c.want...)
			for _, entry := range c.want {
				if got.Get(entry.line) == nil {
					t.Errorf("line %d has a nil set", entry.line)
				}
			}
		})
	}

	t.Run("each covered line has its own set", func(t *testing.T) {
		result := TestRunResult{
			Tests:         []TestMethodResult{perTestResult("ApexClassTest", "testMethodA")},
			ClassCoverage: []ClassCoverage{{ClassName: "ApexClass", CoveredLines: []int{10, 20}}},
		}

		got := NewAggregateCoverageStrategy("ApexClass").TestMethodsPerLine(&result)
		got.Get(10).Add("Other.test")

		if got.Get(20).Has("Other.test") {
			t.Error("adding a test to line 10 added it to line 20")
		}
	})

	t.Run("the fidelity is aggregate", func(t *testing.T) {
		if got := NewAggregateCoverageStrategy("ApexClass").Fidelity(); got != "aggregate" {
			t.Errorf("Fidelity() = %q, want %q", got, "aggregate")
		}
	})
}

func TestFormatDuration(t *testing.T) {
	cases := []struct {
		name string
		ms   float64
		want string
	}{
		{"0 ms", 0, "~0s"},
		{"less than a second", 500, "~0s"},
		{"whole seconds", 45_000, "~45s"},
		{"a fraction of a second is dropped", 59_999, "~59s"},
		{"60 seconds", 60_000, "~1m 0s"},
		{"minutes and seconds", 750_000, "~12m 30s"},
		{"1 ms less than an hour", 3_599_999, "~59m 59s"},
		{"1 hour", 3_600_000, "~1h 0m 0s"},
		{"hours, minutes and seconds", 3_661_000, "~1h 1m 1s"},
		{"more than 2 hours", 7_265_000, "~2h 1m 5s"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := FormatDuration(c.ms); got != c.want {
				t.Errorf("FormatDuration(%v) = %q, want %q", c.ms, got, c.want)
			}
		})
	}
}

func TestFormatRemainingTime(t *testing.T) {
	loopStart := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	setClock := func(t *testing.T, elapsed time.Duration) {
		t.Helper()
		original := now
		now = func() time.Time { return loopStart.Add(elapsed) }
		t.Cleanup(func() { now = original })
	}
	cases := []struct {
		name      string
		elapsed   time.Duration
		completed int
		total     int
		want      string
	}{
		{"nothing completed gives an empty text", time.Second, 0, 10, ""},
		{"1 of 5 completed in 500 ms leaves 2 s", 500 * time.Millisecond, 1, 5, "Remaining: ~2s | "},
		// Each change of one operator in the calculation gives another
		// text: 5m 20s, 16m 0s or 6m 0s.
		{"2 of 10 completed in 60 s leaves 4 minutes", 60 * time.Second, 2, 10, "Remaining: ~4m 0s | "},
		{"all completed leaves 0 s", 200 * time.Millisecond, 10, 10, "Remaining: ~0s | "},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			setClock(t, c.elapsed)

			if got := FormatRemainingTime(loopStart, c.completed, c.total); got != c.want {
				t.Errorf("FormatRemainingTime(start, %d, %d) = %q, want %q", c.completed, c.total, got, c.want)
			}
		})
	}
}
