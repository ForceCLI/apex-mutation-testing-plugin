package service

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ForceCLI/apex-mutation-testing-plugin/messages"
)

// orchClass has one boundary condition on line 3 and one on line 6, so the
// BoundaryCondition mutator gives one mutation for each.
const orchClass = `public class Limits {
	public static Boolean low(Integer x) {
		return x < 1;
	}
	public static Boolean high(Integer x) {
		return x > 9;
	}
}`

// orchUI records the calls of the spinner and the progress.
type orchUI struct {
	calls []string
}

func (u *orchUI) Start(action string) { u.calls = append(u.calls, "spinner.start:"+action) }
func (u *orchUI) Stop(message ...string) {
	u.calls = append(u.calls, "spinner.stop:"+strings.Join(message, ""))
}

type orchProgress struct{ ui *orchUI }

func (p orchProgress) Start(total int, info string) {
	p.ui.calls = append(p.ui.calls, fmt.Sprintf("progress.start:%d|%s", total, info))
}
func (p orchProgress) Update(completed int, info string) {
	p.ui.calls = append(p.ui.calls, fmt.Sprintf("progress.update:%d|%s", completed, info))
}
func (p orchProgress) Finish(info string) { p.ui.calls = append(p.ui.calls, "progress.finish:"+info) }
func (p orchProgress) Stop()              { p.ui.calls = append(p.ui.calls, "progress.stop") }

type orchSource struct{ body string }

func (s orchSource) ClassExists(string) (bool, error) { return true, nil }
func (s orchSource) ReadClass(string) (ApexClass, error) {
	return ApexClass{ID: "01p1", Body: s.body}, nil
}
func (s orchSource) ListDependencies(ApexClass) (TypeDependencies, error) {
	return TypeDependencies{}, nil
}
func (s orchSource) AssessPerimeter([]string) ([]SkippedTestClass, error) { return nil, nil }
func (s orchSource) ReadTestSuiteMembers([]string) ([]TestSuiteMember, error) {
	return nil, nil
}
func (s orchSource) ReadExistingTestSuiteNames([]string) ([]string, error) { return nil, nil }

// orchTestBed is a test bed whose baseline and verdicts the test sets.
type orchTestBed struct {
	baseline   *Baseline
	prepareErr error
	// evaluate answers the evaluation of a mutated body.
	evaluate   func(body string, tests *TestSet) (Verdict, error)
	restoreErr error
	evaluated  []string
	restored   []RestorePolicy
}

func (b *orchTestBed) Prepare(_ ApexClass, _ []string, hooks PrepareHooks) (*Baseline, error) {
	hooks.OnVerifying()
	if b.prepareErr != nil {
		return nil, b.prepareErr
	}
	hooks.OnVerified()
	hooks.OnBaselineStarting()
	return b.baseline, nil
}

func (b *orchTestBed) Evaluate(body string, tests *TestSet) (Verdict, error) {
	b.evaluated = append(b.evaluated, body)
	return b.evaluate(body, tests)
}

func (b *orchTestBed) Restore(policy RestorePolicy) error {
	b.restored = append(b.restored, policy)
	return b.restoreErr
}

// orchBaseline is a baseline in which LimitsTest.low covers line 3 and
// LimitsTest.high covers line 6.
func orchBaseline() *Baseline {
	lines := NewLineTests()
	lines.Add(3, "LimitsTest.low")
	lines.Add(6, "LimitsTest.high")
	return &Baseline{Outcome: "Passed", TestsRan: 2, TestMethodsPerLine: lines, Fidelity: FidelityPerTest, ApplyMs: 2000, RunMs: 3000}
}

// orchVerdict answers a run of the given tests in which the tests named
// in failing fail.
func orchVerdict(tests *TestSet, failing ...string) Verdict {
	result := &TestRunResult{Outcome: "Passed"}
	for _, id := range tests.IDs() {
		outcome := "Pass"
		for _, each := range failing {
			if each == id {
				outcome = "Fail"
				result.Outcome = "Failed"
			}
		}
		result.Tests = append(result.Tests, TestMethodResult{ClassName: TestClassOf(id), MethodName: TestMethodOf(id), Outcome: outcome})
	}
	return Verdict{Result: result}
}

type orchRun struct {
	ui      *orchUI
	bed     *orchTestBed
	service *MutationTestingService
}

func orchService(t *testing.T, bed *orchTestBed, change func(parameter *Parameter)) orchRun {
	t.Helper()
	previous := now
	fixed := time.Unix(1700000000, 0)
	now = func() time.Time { return fixed }
	t.Cleanup(func() { now = previous })
	parameter := Parameter{ApexClassName: "Limits", ApexTestClassNames: []string{"LimitsTest"}, IncludeMutators: []string{"BoundaryCondition"}}
	if change != nil {
		change(&parameter)
	}
	ui := &orchUI{}
	service, err := NewMutationTestingService(orchProgress{ui}, ui, Engine{Source: orchSource{body: orchClass}, TestBed: bed}, parameter, messages.Load())
	if err != nil {
		t.Fatal(err)
	}
	return orchRun{ui: ui, bed: bed, service: service}
}

var orchPreamble = []string{
	`spinner.start:Fetching "Limits" ApexClass content`,
	"spinner.stop:Done",
	`spinner.start:Analyzing class dependencies for "Limits"`,
	"spinner.stop:Done",
	`spinner.start:Verifying "Limits" apex class compilation`,
	"spinner.stop:Done",
	`spinner.start:Executing "LimitsTest" tests to get coverage`,
}

func orchAssertCalls(t *testing.T, got []string, want ...[]string) {
	t.Helper()
	var all []string
	for _, part := range want {
		all = append(all, part...)
	}
	if !reflect.DeepEqual(got, all) {
		t.Errorf("calls =\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(all, "\n  "))
	}
}

func orchStatuses(result *Result) []string {
	var statuses []string
	for _, mutant := range result.Mutants {
		statuses = append(statuses, fmt.Sprintf("%d:%s:%s", mutant.Location.Start.Line, mutant.Replacement, mutant.Status))
	}
	return statuses
}

func TestProcessEvaluatesEachMutationAndRestoresTheClass(t *testing.T) {
	bed := &orchTestBed{baseline: orchBaseline()}
	bed.evaluate = func(_ string, tests *TestSet) (Verdict, error) { return orchVerdict(tests, "LimitsTest.low"), nil }
	run := orchService(t, bed, nil)
	result, err := run.service.Process()
	if err != nil {
		t.Fatal(err)
	}
	orchAssertCalls(t, run.ui.calls, orchPreamble, []string{
		"spinner.stop:Original tests passed",
		`spinner.start:Generating mutants for "Limits" ApexClass`,
		"spinner.stop:2 mutations generated",
		"spinner.start:Estimated time: ~10s",
		"spinner.stop:Deploy: ~2s/iteration | Test: ~3s/iteration | Mutants: 2 | Groups: 2",
		"progress.start:2|Starting mutation testing",
		`progress.update:0|Deploying "<=" mutation at line 3`,
		`progress.update:0|Running 1 tests methods for "<=" mutation at line 3`,
		"progress.update:1|Remaining: ~0s | Mutation result: mutant killed",
		`progress.update:1|Remaining: ~0s | Deploying ">=" mutation at line 6`,
		`progress.update:1|Remaining: ~0s | Running 1 tests methods for ">=" mutation at line 6`,
		"progress.update:2|Remaining: ~0s | Mutation result: zombie",
		"progress.finish:All mutations evaluated",
		`spinner.start:Rolling back "Limits" ApexClass to its original state`,
		"spinner.stop:Done",
	})
	if got := orchStatuses(result); !reflect.DeepEqual(got, []string{"3:<=:Killed", "6:>=:Survived"}) {
		t.Errorf("statuses = %v", got)
	}
	killed := result.Mutants[0]
	want := &Attribution{CoveredBy: []string{"LimitsTest.low"}, KilledBy: []string{"LimitsTest.low"}, TestsCompleted: 1}
	if !reflect.DeepEqual(killed.Attribution, want) || killed.Original != "<" || killed.MutatorName != "BoundaryConditionMutator" {
		t.Errorf("mutant = %+v, attribution = %+v", killed, killed.Attribution)
	}
	if killed.ID != "Limits-3-11-25-1700000000000" && !strings.HasPrefix(killed.ID, "Limits-3-11-") {
		t.Errorf("id = %q", killed.ID)
	}
	if killed.Location != (Location{Start: Position{Line: 3, Column: 12}, End: Position{Line: 3, Column: 13}}) {
		t.Errorf("location = %+v", killed.Location)
	}
	if want := strings.Replace(orchClass, "x < 1", "x <= 1", 1); bed.evaluated[0] != want {
		t.Errorf("deployed body =\n%s", bed.evaluated[0])
	}
	if !reflect.DeepEqual(bed.restored, []RestorePolicy{RunTests}) {
		t.Errorf("restored = %v", bed.restored)
	}
	if !reflect.DeepEqual(result.TestFiles, []string{"LimitsTest"}) || result.SourceFile != "Limits" || result.SourceFileContent != orchClass {
		t.Errorf("result = %+v", result)
	}
	if score := CalculateScore(result); score != 50 {
		t.Errorf("score = %v", score)
	}
}

func TestProcessGroupsMutationsWithDisjointTests(t *testing.T) {
	bed := &orchTestBed{baseline: orchBaseline()}
	bed.evaluate = func(_ string, tests *TestSet) (Verdict, error) { return orchVerdict(tests, "LimitsTest.high"), nil }
	run := orchService(t, bed, func(parameter *Parameter) { grouping := true; parameter.MutationGrouping = &grouping })
	result, err := run.service.Process()
	if err != nil {
		t.Fatal(err)
	}
	orchAssertCalls(t, run.ui.calls[9:], []string{
		"spinner.stop:2 mutations generated",
		"spinner.start:Grouping 2 mutations to minimize deployments",
		"spinner.stop:Mutation grouping enabled — packed 2 mutations into 1 group(s) (50% fewer deployments, lower bound 1) — exact: confirmed optimal",
		"spinner.start:Estimated time: ~5s",
		"spinner.stop:Deploy: ~2s/iteration | Test: ~3s/iteration | Mutants: 2 | Groups: 1",
		"progress.start:2|Starting mutation testing",
		"progress.update:0|Evaluating 2 mutations on lines 3, 6",
		"progress.update:2|Remaining: ~0s | Group of 2 evaluated: 1 killed, 1 survived",
		"progress.finish:All mutations evaluated",
		`spinner.start:Rolling back "Limits" ApexClass to its original state`,
		"spinner.stop:Done",
	})
	if got := orchStatuses(result); !reflect.DeepEqual(got, []string{"3:<=:Survived", "6:>=:Killed"}) {
		t.Errorf("statuses = %v", got)
	}
	want := strings.Replace(strings.Replace(orchClass, "x < 1", "x <= 1", 1), "x > 9", "x >= 9", 1)
	if len(bed.evaluated) != 1 || bed.evaluated[0] != want {
		t.Errorf("deployed bodies = %q", bed.evaluated)
	}
}

func TestGroupThatDoesNotCompileIsEvaluatedOneMutationAtATime(t *testing.T) {
	cases := []struct {
		name     string
		evaluate func(body string, tests *TestSet) (Verdict, error)
		want     []string
		reasons  []string
	}{
		{
			name: "the group and one of its mutations do not compile",
			evaluate: func(body string, tests *TestSet) (Verdict, error) {
				if strings.Contains(body, "x <= 1") {
					return Verdict{NotCompilable: true, Detail: "Deployment failed:\n[Limits:3:1] no"}, nil
				}
				return orchVerdict(tests), nil
			},
			want:    []string{"3:<=:CompileError", "6:>=:Survived"},
			reasons: []string{"Deployment failed:\n[Limits:3:1] no", ""},
		},
		{
			name: "the run of the group lacks the outcome of a test",
			evaluate: func(_ string, tests *TestSet) (Verdict, error) {
				if tests.Len() > 1 {
					return orchVerdict(NewTestSet("LimitsTest.low"), "LimitsTest.low"), nil
				}
				return orchVerdict(tests, "LimitsTest.low"), nil
			},
			want:    []string{"3:<=:Killed", "6:>=:Survived"},
			reasons: []string{"", ""},
		},
		{
			name: "the evaluation of the group and of one mutation fails",
			evaluate: func(body string, tests *TestSet) (Verdict, error) {
				if strings.Contains(body, "x >= 9") {
					return Verdict{}, errors.New("UNABLE_TO_LOCK_ROW")
				}
				return orchVerdict(tests), nil
			},
			want:    []string{"3:<=:Survived", "6:>=:RuntimeError"},
			reasons: []string{"", "UNABLE_TO_LOCK_ROW"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bed := &orchTestBed{baseline: orchBaseline(), evaluate: c.evaluate}
			run := orchService(t, bed, func(parameter *Parameter) { grouping := true; parameter.MutationGrouping = &grouping })
			result, err := run.service.Process()
			if err != nil {
				t.Fatal(err)
			}
			if got := orchStatuses(result); !reflect.DeepEqual(got, c.want) {
				t.Errorf("statuses = %v", got)
			}
			for index, mutant := range result.Mutants {
				if mutant.StatusReason != c.reasons[index] {
					t.Errorf("reason %d = %q", index, mutant.StatusReason)
				}
			}
			orchAssertCalls(t, run.ui.calls[15:19], []string{
				"progress.update:0|Evaluating 2 mutations on lines 3, 6",
				"progress.update:0|" + messages.Load().Get("info.groupingFallback", 2),
				"progress.update:2|Remaining: ~0s | Fallback for group of 2 complete",
				"progress.finish:All mutations evaluated",
			})
			if len(bed.evaluated) != 3 {
				t.Errorf("%d evaluations, want 3", len(bed.evaluated))
			}
		})
	}
}

func TestSingleMutationOutcomes(t *testing.T) {
	cases := []struct {
		name       string
		evaluate   func(body string, tests *TestSet) (Verdict, error)
		wantStatus string
		wantUpdate string
	}{
		{
			name:       "the mutant does not compile",
			evaluate:   func(string, *TestSet) (Verdict, error) { return Verdict{NotCompilable: true, Detail: "no"}, nil },
			wantStatus: "CompileError",
			wantUpdate: "progress.update:1|Remaining: ~0s | Mutation result: compile error at line 3",
		},
		{
			name:       "the evaluation fails",
			evaluate:   func(string, *TestSet) (Verdict, error) { return Verdict{}, errors.New("socket hang up") },
			wantStatus: "RuntimeError",
			wantUpdate: "progress.update:1|Remaining: ~0s | Mutation result: runtime error (socket hang up)",
		},
		{
			name: "the run stopped before the covering test and did not pass",
			evaluate: func(string, *TestSet) (Verdict, error) {
				return Verdict{Result: &TestRunResult{Outcome: "Failed"}}, nil
			},
			wantStatus: "Killed",
			wantUpdate: "progress.update:1|Remaining: ~0s | Mutation result: mutant killed",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bed := &orchTestBed{baseline: orchBaseline(), evaluate: c.evaluate}
			run := orchService(t, bed, func(parameter *Parameter) { parameter.Lines = []string{"3"} })
			result, err := run.service.Process()
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Mutants) != 1 || result.Mutants[0].Status != c.wantStatus {
				t.Errorf("mutants = %+v", result.Mutants)
			}
			found := false
			for _, call := range run.ui.calls {
				found = found || call == c.wantUpdate
			}
			if !found {
				t.Errorf("calls lack %q:\n  %s", c.wantUpdate, strings.Join(run.ui.calls, "\n  "))
			}
		})
	}
}

func TestDryRunReturnsPendingMutants(t *testing.T) {
	bed := &orchTestBed{baseline: orchBaseline()}
	run := orchService(t, bed, func(parameter *Parameter) { parameter.DryRun = true })
	result, err := run.service.Process()
	if err != nil {
		t.Fatal(err)
	}
	orchAssertCalls(t, run.ui.calls[7:], []string{
		"spinner.stop:Original tests passed",
		`spinner.start:Generating mutants for "Limits" ApexClass`,
		"spinner.stop:2 mutations generated",
		"spinner.start:Estimated time: ~10s",
		"spinner.stop:Deploy: ~2s/iteration | Test: ~3s/iteration | Mutants: 2 | Groups: 2",
	})
	if got := orchStatuses(result); !reflect.DeepEqual(got, []string{"3:<=:Pending", "6:>=:Pending"}) {
		t.Errorf("statuses = %v", got)
	}
	if len(bed.evaluated) != 0 || len(bed.restored) != 0 || result.Mutants[0].Attribution != nil {
		t.Errorf("a dry run evaluated or restored: %+v", bed)
	}
}

func TestRollbackFailureIsReported(t *testing.T) {
	bed := &orchTestBed{baseline: orchBaseline(), restoreErr: errors.New("Deployment failed:\n[Limits:1:1] \u202equota exceeded")}
	bed.evaluate = func(_ string, tests *TestSet) (Verdict, error) { return orchVerdict(tests), nil }
	run := orchService(t, bed, nil)
	_, err := run.service.Process()
	want := "Rollback of 'Limits' failed. Underlying cause: Deployment failed: [Limits:1:1] quota exceeded. The class on the target org is still in a mutated state. Redeploy manually."
	if err == nil || err.Error() != want {
		t.Errorf("err = %v", err)
	}
	if last := run.ui.calls[len(run.ui.calls)-1]; last != "spinner.stop:Rollback FAILED — 'Limits' remains in a mutated state on the target org. Redeploy the original class manually." {
		t.Errorf("last call = %q", last)
	}
}

func TestBaselineErrors(t *testing.T) {
	m := messages.Load()
	cases := []struct {
		name      string
		change    func(bed *orchTestBed)
		perimeter []string
		wantErr   string
		wantName  string
		wantCalls []string
	}{
		{
			name: "the class does not compile",
			change: func(bed *orchTestBed) {
				bed.prepareErr = &CompilationCheckFailedError{Reason: errors.New("Deployment failed:\nx")}
			},
			wantErr:   m.Get("error.compilabilityCheckFailed", "Limits", "Deployment failed:\nx"),
			wantCalls: []string{`spinner.start:Verifying "Limits" apex class compilation`, "spinner.stop:"},
		},
		{
			name:      "the preparation fails for another reason",
			change:    func(bed *orchTestBed) { bed.prepareErr = errors.New("INVALID_SESSION_ID") },
			wantErr:   "INVALID_SESSION_ID",
			wantCalls: []string{`spinner.start:Verifying "Limits" apex class compilation`},
		},
		{
			name: "a test fails",
			change: func(bed *orchTestBed) {
				bed.baseline.Outcome, bed.baseline.OtherFailureCount = "Failed", 2
				bed.baseline.CompileFailures = []BaselineCompileFailure{{ClassName: "limitstest", Message: "line 1: bad"}}
			},
			wantErr:   "Original tests failed! Cannot proceed with mutation testing.\nTest outcome: Failed\nFailing tests: 2\n" + m.Get("info.testClassNotUsable", "LimitsTest", "", m.Get("info.reasonDoesNotCompile", " (line 1: bad)")) + "\n",
			wantCalls: []string{`spinner.start:Executing "LimitsTest" tests to get coverage`, "spinner.stop:"},
		},
		{
			name:      "no test ran",
			change:    func(bed *orchTestBed) { bed.baseline.TestsRan = 0 },
			wantErr:   "No tests were executed! Check that:\n- Test class(es) 'LimitsTest' exist\n- Test methods have @IsTest annotation\n- Test class(es) are properly deployed",
			wantCalls: []string{`spinner.start:Executing "LimitsTest" tests to get coverage`, "spinner.stop:"},
		},
		{
			name: "every test class fails to compile",
			change: func(bed *orchTestBed) {
				bed.baseline.CompileFailures = []BaselineCompileFailure{{ClassName: "LimitsTest", Message: "boom"}}
			},
			wantErr:  m.Get("error.noUsableTestClass", "Limits", m.Get("info.testClassNotUsable", "LimitsTest", "", m.Get("info.reasonDoesNotCompile", " (boom)"))),
			wantName: "NoUsableTestClassError",
			wantCalls: []string{
				`spinner.start:Executing "LimitsTest" tests to get coverage`, "spinner.stop:",
				"spinner.start:" + m.Get("info.testClassNotUsable", "LimitsTest", "", m.Get("info.reasonDoesNotCompile", " (boom)")), "spinner.stop:",
			},
		},
		{
			name:      "no line is covered",
			change:    func(bed *orchTestBed) { bed.baseline.TestMethodsPerLine = NewLineTests() },
			wantErr:   m.Get("error.noCoverage", "Limits", "LimitsTest"),
			wantCalls: []string{"spinner.start:" + m.Get("info.testClassNotUsable", "LimitsTest", "", m.Get("info.reasonNoCoverage")), "spinner.stop:"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bed := &orchTestBed{baseline: orchBaseline()}
			c.change(bed)
			run := orchService(t, bed, nil)
			_, err := run.service.Process()
			if err == nil || err.Error() != c.wantErr {
				t.Errorf("err = %q\nwant  %q", err, c.wantErr)
			}
			var named *NamedError
			if c.wantName != "" && (!errors.As(err, &named) || named.Name != c.wantName) {
				t.Errorf("error name: %v", err)
			}
			tail := run.ui.calls[max(0, len(run.ui.calls)-len(c.wantCalls)):]
			if !reflect.DeepEqual(tail, c.wantCalls) {
				t.Errorf("last calls =\n  %s", strings.Join(run.ui.calls, "\n  "))
			}
		})
	}
}

func TestPerimeterIsReducedAfterTheBaseline(t *testing.T) {
	bed := &orchTestBed{baseline: orchBaseline()}
	bed.baseline.CompileFailures = []BaselineCompileFailure{{ClassName: "BrokenTest", Message: "line 2: bad\u0007"}}
	bed.evaluate = func(_ string, tests *TestSet) (Verdict, error) { return orchVerdict(tests), nil }
	run := orchService(t, bed, func(parameter *Parameter) {
		parameter.ApexTestClassNames = []string{"BrokenTest", "LimitsTest", "IdleTest"}
		parameter.TestClassOrigins = map[string][]string{"brokentest": {"Nightly"}, "idletest": {"Nightly", "Weekly"}}
		parameter.DryRun = true
	})
	result, err := run.service.Process()
	if err != nil {
		t.Fatal(err)
	}
	orchAssertCalls(t, run.ui.calls[6:12], []string{
		`spinner.start:Executing "BrokenTest, LimitsTest, IdleTest" tests to get coverage`,
		"spinner.stop:Original tests passed",
		"spinner.start:Skipping test class 'BrokenTest' (contributed by test suite 'Nightly'): it does not compile (line 2: bad).",
		"spinner.stop:",
		"spinner.start:Skipping test class 'IdleTest' (contributed by test suite 'Nightly', 'Weekly'): it contributed no covered lines.",
		"spinner.stop:",
	})
	if !reflect.DeepEqual(result.TestFiles, []string{"LimitsTest"}) {
		t.Errorf("test files = %v", result.TestFiles)
	}
}

func TestAggregateCoverageKeepsEveryTestClass(t *testing.T) {
	bed := &orchTestBed{baseline: orchBaseline()}
	bed.baseline.Fidelity = FidelityAggregate
	run := orchService(t, bed, func(parameter *Parameter) {
		parameter.ApexTestClassNames = []string{"LimitsTest", "IdleTest"}
		parameter.DryRun = true
	})
	result, err := run.service.Process()
	if err != nil {
		t.Fatal(err)
	}
	if want := "spinner.stop:Original tests passed (" + messages.Load().Get("info.aggregatedCoverageOnly") + ")"; run.ui.calls[7] != want {
		t.Errorf("call = %q", run.ui.calls[7])
	}
	if !reflect.DeepEqual(result.TestFiles, []string{"LimitsTest", "IdleTest"}) {
		t.Errorf("test files = %v", result.TestFiles)
	}
}

func TestTestMethodFilters(t *testing.T) {
	baseline := func() *Baseline {
		b := orchBaseline()
		b.TestMethodsPerLine.Add(3, "OtherTest.low")
		b.TestMethodsPerLine.Add(6, "OtherTest.edge")
		return b
	}
	cases := []struct {
		name   string
		change func(parameter *Parameter)
		want   map[int][]string
	}{
		{"a bare name keeps that method of every class", func(p *Parameter) { p.IncludeTestMethods = []string{"low"} }, map[int][]string{3: {"LimitsTest.low", "OtherTest.low"}}},
		{"a qualified name keeps one method", func(p *Parameter) { p.IncludeTestMethods = []string{"OtherTest.low"} }, map[int][]string{3: {"OtherTest.low"}}},
		{"an excluded bare name removes that method of every class", func(p *Parameter) { p.ExcludeTestMethods = []string{"low"} }, map[int][]string{6: {"LimitsTest.high", "OtherTest.edge"}}},
		{"an excluded qualified name removes one method", func(p *Parameter) { p.ExcludeTestMethods = []string{"LimitsTest.high"} }, map[int][]string{3: {"LimitsTest.low", "OtherTest.low"}, 6: {"OtherTest.edge"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bed := &orchTestBed{baseline: baseline()}
			run := orchService(t, bed, func(parameter *Parameter) {
				parameter.ApexTestClassNames = []string{"LimitsTest", "OtherTest"}
				c.change(parameter)
			})
			got := map[int][]string{}
			bed.evaluate = func(body string, tests *TestSet) (Verdict, error) {
				line := 3
				if strings.Contains(body, "x >= 9") {
					line = 6
				}
				got[line] = tests.IDs()
				return orchVerdict(tests), nil
			}
			if _, err := run.service.Process(); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("tests by line = %v", got)
			}
		})
	}
}

func TestNoMutationsAndConstructorErrors(t *testing.T) {
	bed := &orchTestBed{baseline: orchBaseline()}
	run := orchService(t, bed, func(parameter *Parameter) { parameter.IncludeMutators = []string{"Switch"} })
	_, err := run.service.Process()
	if want := messages.Load().Get("error.noMutations", "Limits", 2); err == nil || err.Error() != want {
		t.Errorf("err = %v", err)
	}
	if last := run.ui.calls[len(run.ui.calls)-1]; last != "spinner.stop:0 mutations generated" {
		t.Errorf("last call = %q", last)
	}

	for _, parameter := range []Parameter{{SkipPatterns: []string{"("}}, {Lines: []string{"x"}}} {
		if _, err := NewMutationTestingService(nil, nil, Engine{}, parameter, messages.Load()); err == nil {
			t.Errorf("no error for %+v", parameter)
		}
	}
}

func TestSkipPatternsAndLinesLimitTheMutations(t *testing.T) {
	bed := &orchTestBed{baseline: orchBaseline()}
	run := orchService(t, bed, func(parameter *Parameter) {
		parameter.DryRun = true
		parameter.SkipPatterns = []string{`x > \d`}
	})
	result, err := run.service.Process()
	if err != nil {
		t.Fatal(err)
	}
	if got := orchStatuses(result); !reflect.DeepEqual(got, []string{"3:<=:Pending"}) {
		t.Errorf("statuses = %v", got)
	}
}

func TestCalculateScore(t *testing.T) {
	cases := []struct {
		statuses []string
		want     float64
	}{
		{nil, 0},
		{[]string{StatusCompileError, StatusCompileError}, 0},
		{[]string{StatusKilled, StatusSurvived}, 50},
		{[]string{StatusKilled, StatusRuntimeError, StatusSurvived, StatusCompileError}, 66.66666666666666},
		{[]string{StatusKilled, StatusKilled}, 100},
		{[]string{StatusSurvived, StatusNoCoverage, StatusPending}, 0},
	}
	for _, c := range cases {
		result := &Result{}
		for _, status := range c.statuses {
			result.Mutants = append(result.Mutants, Mutant{Status: status})
		}
		if got := CalculateScore(result); got != c.want {
			t.Errorf("%v: score = %v, want %v", c.statuses, got, c.want)
		}
	}
}
