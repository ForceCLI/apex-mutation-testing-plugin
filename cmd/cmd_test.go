package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/ForceCLI/force/sfplugin"

	"github.com/ForceCLI/apex-mutation-testing-plugin/sfapi"
	"github.com/ForceCLI/apex-mutation-testing-plugin/sfapi/sfapitest"
)

func readTestdata(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("..", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// mutationCoverage lists the lines of testdata/Mutation.cls that each test
// method of testdata/MutationTest.cls and MutationBulkTest.cls executes.
// The lines were read from the classes: testRun calls run, which calls
// getString, num and chain and creates an instance, which runs the field
// initializer on line 2.
var mutationCoverage = map[string][]int{
	"MutationTest.testRun":     {2, 5, 6, 7, 8, 9, 10, 11, 12, 13, 15, 19, 31, 35},
	"MutationTest.testNum":     {19},
	"MutationTest.testFlag":    {23, 27},
	"MutationBulkTest.testNum": {19},
}

var mutationTestMethods = map[string][]string{
	"MutationTest":     {"testRun", "testNum", "testFlag"},
	"MutationBulkTest": {"testNum"},
}

// mutationOrg returns an org that holds the classes of testdata and the
// suite of upstream's end-to-end test.  A test fails when fails reports so
// for the body of Mutation that is deployed when the test runs.
func mutationOrg(t *testing.T, fails func(body, test string) bool) *sfapitest.Org {
	t.Helper()
	org := &sfapitest.Org{Suites: map[string][]string{"MutationSuite": {"MutationBulkTest"}}}
	for _, name := range []string{"Mutation", "MutationTest", "MutationBulkTest"} {
		org.AddClass(name, readTestdata(t, name+".cls"))
	}
	org.RunTests = func(o *sfapitest.Org, request sfapi.TestRequest) []sfapitest.TestOutcome {
		var outcomes []sfapitest.TestOutcome
		for _, item := range request.Tests {
			methods := item.TestMethods
			if methods == nil {
				methods = mutationTestMethods[item.ClassName]
			}
			for _, method := range methods {
				id := item.ClassName + "." + method
				outcome := sfapitest.TestOutcome{ClassName: item.ClassName, MethodName: method, Outcome: "Pass", Coverage: map[string][]int{"Mutation": mutationCoverage[id]}}
				if fails != nil && fails(o.ClassBody("Mutation"), id) {
					outcome.Outcome, outcome.Message = "Fail", "System.AssertException: Assertion Failed"
					outcomes = append(outcomes, outcome)
					// A run stops at the first failing test.
					return outcomes
				}
				outcomes = append(outcomes, outcome)
			}
		}
		return outcomes
	}
	return org
}

type runResult struct {
	stdout string
	stderr string
	exit   int
}

// runCommand runs the command against the org in a new working directory
// that holds an empty "mutations" directory.
func runCommand(t *testing.T, org *sfapitest.Org, args ...string) runResult {
	t.Helper()
	if dir, _ := os.Getwd(); !strings.HasSuffix(dir, "-work") {
		work := filepath.Join(t.TempDir(), "project-work")
		if err := os.MkdirAll(filepath.Join(work, "mutations"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Chdir(work)
	}
	previousConnect, previousStdin := connect, stdinIsTerminal
	connect = func() (sfapi.Conn, error) { return org.Conn(), nil }
	stdinIsTerminal = func() bool { return false }
	t.Cleanup(func() { connect, stdinIsTerminal = previousConnect, previousStdin })
	t.Setenv("TERM", "xterm")
	var stdout, stderr bytes.Buffer
	exit := Run(append(strings.Fields(commandID), args...), &stdout, &stderr)
	return runResult{stdout: stdout.String(), stderr: stderr.String(), exit: exit}
}

type reportMutant struct {
	ID           string   `json:"id"`
	MutatorName  string   `json:"mutatorName"`
	Replacement  string   `json:"replacement"`
	Status       string   `json:"status"`
	StatusReason string   `json:"statusReason"`
	CoveredBy    []string `json:"coveredBy"`
	KilledBy     []string `json:"killedBy"`
	Location     struct {
		Start struct{ Line, Column int }
		End   struct{ Line, Column int }
	} `json:"location"`
}

type reportDocument struct {
	Files map[string]struct {
		Source  string         `json:"source"`
		Mutants []reportMutant `json:"mutants"`
	} `json:"files"`
	TestFiles map[string]struct {
		Tests []struct{ ID string }
	} `json:"testFiles"`
}

var timestamp = regexp.MustCompile(`\d{13}`)

func parseReport(t *testing.T, data string) reportDocument {
	t.Helper()
	var document reportDocument
	if err := json.Unmarshal([]byte(data), &document); err != nil {
		t.Fatal(err)
	}
	return document
}

func readReport(t *testing.T, dir string) reportDocument {
	t.Helper()
	page, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	const open = `<script id="mutation-report-data" type="application/json">`
	rest := string(page)[strings.Index(string(page), open)+len(open):]
	return parseReport(t, rest[:strings.Index(rest, "</script>")])
}

// normalized returns the mutants as upstream's snapshot tool orders them,
// with the time removed from each id and without the fields that depend on
// the outcome of the tests.
func normalized(mutants []reportMutant) []reportMutant {
	result := append([]reportMutant{}, mutants...)
	for index := range result {
		result[index].ID = timestamp.ReplaceAllString(result[index].ID, "E2E_TEST")
		result[index].Status, result[index].StatusReason, result[index].KilledBy = "", "", nil
	}
	sort.SliceStable(result, func(i, j int) bool {
		a, b := result[i], result[j]
		if a.Location.Start.Line != b.Location.Start.Line {
			return a.Location.Start.Line < b.Location.Start.Line
		}
		if a.Location.Start.Column != b.Location.Start.Column {
			return a.Location.Start.Column < b.Location.Start.Column
		}
		if a.MutatorName != b.MutatorName {
			return a.MutatorName < b.MutatorName
		}
		return a.Replacement < b.Replacement
	})
	return result
}

// The golden file is the report of upstream's end-to-end test: 57 mutants
// of testdata/Mutation.cls.  The mutants of the port must have the same
// ids (line, column and token index), mutator names, replacements,
// locations and covering tests.  The golden file lists no covering tests
// for the 7 mutants its org did not compile; the fake org compiles every
// mutant, so the covering tests of those 7 are not compared.
func TestRunGeneratesTheMutantsOfTheUpstreamGoldenReport(t *testing.T) {
	golden := parseReport(t, readTestdata(t, "golden-report.json"))
	want := normalized(golden.Files["Mutation.cls"].Mutants)
	if len(want) != 57 {
		t.Fatalf("the golden file has %d mutants", len(want))
	}
	for name, extra := range map[string][]string{"one deployment for each mutant": nil, "grouped": {"--mutation-grouping"}} {
		t.Run(name, func(t *testing.T) {
			org := mutationOrg(t, nil)
			original := org.ClassBody("Mutation")
			result := runCommand(t, org, append([]string{"-c", "Mutation", "-t", "MutationTest", "--test-suite", "MutationSuite"}, extra...)...)
			if result.exit != 0 {
				t.Fatalf("exit = %d\n%s\n%s", result.exit, result.stdout, result.stderr)
			}
			document := readReport(t, "mutations")
			file := document.Files["Mutation.cls"]
			got := normalized(file.Mutants)
			if len(got) != len(want) {
				t.Fatalf("%d mutants, want %d", len(got), len(want))
			}
			for index := range want {
				if want[index].CoveredBy == nil {
					got[index].CoveredBy = nil
				}
				if !reflect.DeepEqual(got[index], want[index]) {
					t.Errorf("mutant %d:\n got %+v\nwant %+v", index, got[index], want[index])
				}
			}
			// The org of the golden file returned the class without its last
			// line break.
			if strings.TrimSuffix(file.Source, "\n") != golden.Files["Mutation.cls"].Source {
				t.Errorf("the source of the report differs")
			}
			if !reflect.DeepEqual(document.TestFiles, golden.TestFiles) {
				t.Errorf("testFiles = %+v", document.TestFiles)
			}
			if org.ClassBody("Mutation") != original {
				t.Errorf("the class was not restored")
			}
			if org.Containers() != 0 {
				t.Errorf("%d containers remain", org.Containers())
			}
			if extra != nil && !strings.Contains(result.stdout, "Grouping 57 mutations to minimize deployments... Mutation grouping enabled — packed 57 mutations into 51 group(s) (11% fewer deployments, lower bound 51) — exact: confirmed optimal\n") {
				t.Errorf("unexpected grouping line:\n%s", result.stdout)
			}
		})
	}
}

const calcClass = `public class Calc {
	public static Integer add(Integer a, Integer b) {
		return a + b;
	}
}`

// calcOrg holds a class with one method and one test, which fails for
// every mutant that changes "a + b" except the one that divides.
func calcOrg() *sfapitest.Org {
	org := &sfapitest.Org{}
	org.AddClass("Calc", calcClass)
	org.AddClass("CalcTest", "@IsTest class CalcTest {}")
	org.RunTests = func(o *sfapitest.Org, request sfapi.TestRequest) []sfapitest.TestOutcome {
		outcome := sfapitest.TestOutcome{ClassName: "CalcTest", MethodName: "adds", Outcome: "Pass", Coverage: map[string][]int{"Calc": {3}}}
		if body := o.ClassBody("Calc"); body != calcClass && !strings.Contains(body, "a / b") {
			outcome.Outcome = "Fail"
		}
		return []sfapitest.TestOutcome{outcome}
	}
	org.CompileProblem = func(_ *sfapitest.Class, body string) (string, bool) {
		return "Illegal assignment from Integer to Integer", strings.Contains(body, "return null")
	}
	return org
}

func TestRunPrintsTheOutputOfUpstream(t *testing.T) {
	org := calcOrg()
	result := runCommand(t, org, "-c", "Calc", "-t", "CalcTest", "--include-mutators", "ArithmeticOperator", "NullReturn")
	if result.exit != 0 {
		t.Fatalf("exit = %d\n%s", result.exit, result.stderr)
	}
	want := `Running mutation testing for "Calc" with test class(es) "CalcTest"
Fetching "Calc" ApexClass content... Done
Analyzing class dependencies for "Calc"... Done
Verifying "Calc" apex class compilation... Done
Executing "CalcTest" tests to get coverage... Original tests passed
Generating mutants for "Calc" ApexClass... 4 mutations generated
Estimated time: ~0s... Deploy: ~0s/iteration | Test: ~0s/iteration | Mutants: 4 | Groups: 4
Rolling back "Calc" ApexClass to its original state... Done
Report has been generated at this location: mutations
Mutation score: 66.66666666666666%
💡 Enjoying apex-mutation-testing?
Your contribution helps us provide fast support 🚀 and high quality features 🔥
Become a sponsor: https://github.com/sponsors/scolladon 💙
`
	if result.stdout != want {
		t.Errorf("stdout =\n%s\nwant\n%s", result.stdout, want)
	}
	if want := "MUTATION TESTING PROGRESS | ████████████████████████████████████████ | 4/4 All mutations evaluated\n"; result.stderr != want {
		t.Errorf("stderr = %q", result.stderr)
	}
	statuses := map[string]string{}
	for _, mutant := range readReport(t, "mutations").Files["Calc.cls"].Mutants {
		statuses[mutant.MutatorName+" "+mutant.Replacement] = mutant.Status + " " + mutant.StatusReason
	}
	wantStatuses := map[string]string{
		"ArithmeticOperatorMutator -": "Killed ",
		"ArithmeticOperatorMutator *": "Killed ",
		"ArithmeticOperatorMutator /": "Survived ",
		"NullReturnMutator null":      "CompileError Deployment failed:\n[Calc:1:1] Illegal assignment from Integer to Integer",
	}
	if !reflect.DeepEqual(statuses, wantStatuses) {
		t.Errorf("statuses = %q", statuses)
	}
	if org.ClassBody("Calc") != calcClass {
		t.Errorf("the class was not restored")
	}
}

func TestDryRunListsTheMutantsWithoutEvaluatingThem(t *testing.T) {
	org := calcOrg()
	result := runCommand(t, org, "--apex-class", "Calc", "--test-class=CalcTest", "-d", "--include-mutators", "ArithmeticOperator")
	want := `Running dry run mutation testing for "Calc" with test class(es) "CalcTest"
Fetching "Calc" ApexClass content... Done
Analyzing class dependencies for "Calc"... Done
Verifying "Calc" apex class compilation... Done
Executing "CalcTest" tests to get coverage... Original tests passed
Generating mutants for "Calc" ApexClass... 3 mutations generated
Estimated time: ~0s... Deploy: ~0s/iteration | Test: ~0s/iteration | Mutants: 3 | Groups: 3
Report has been generated at this location: mutations
💡 Enjoying apex-mutation-testing?
Your contribution helps us provide fast support 🚀 and high quality features 🔥
Become a sponsor: https://github.com/sponsors/scolladon 💙
`
	if result.exit != 0 || result.stdout != want || result.stderr != "" {
		t.Errorf("exit = %d, stderr = %q, stdout =\n%s", result.exit, result.stderr, result.stdout)
	}
	// The original class is deployed once, to check that it compiles.
	if !reflect.DeepEqual(org.Deployed, []string{calcClass}) {
		t.Errorf("deployed = %q", org.Deployed)
	}
	for _, mutant := range readReport(t, "mutations").Files["Calc.cls"].Mutants {
		if mutant.Status != "Pending" || mutant.CoveredBy != nil {
			t.Errorf("mutant = %+v", mutant)
		}
	}
}

type envelope struct {
	Status   int             `json:"status"`
	Result   json.RawMessage `json:"result"`
	Warnings []string        `json:"warnings"`
	Name     string          `json:"name"`
	Message  string          `json:"message"`
	ExitCode int             `json:"exitCode"`
}

func parseEnvelope(t *testing.T, output string) envelope {
	t.Helper()
	var parsed envelope
	if err := json.Unmarshal([]byte(output), &parsed); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, output)
	}
	return parsed
}

func TestJSONOutput(t *testing.T) {
	result := runCommand(t, calcOrg(), "-c", "Calc", "-t", "CalcTest,Missing", "--include-mutators", "ArithmeticOperator", "--json")
	parsed := parseEnvelope(t, result.stdout)
	if result.exit != 0 || result.stderr != "" || parsed.Status != 0 || !strings.Contains(string(parsed.Result), `"score": 66.66666666666666`) {
		t.Errorf("exit = %d, stderr = %q, stdout = %s", result.exit, result.stderr, result.stdout)
	}
	if want := []string{"Skipping test class 'Missing': it could not be found on this org."}; !reflect.DeepEqual(parsed.Warnings, want) {
		t.Errorf("warnings = %q", parsed.Warnings)
	}

	result = runCommand(t, calcOrg(), "-c", "Calc", "-t", "CalcTest", "--dry-run", "--json")
	parsed = parseEnvelope(t, result.stdout)
	var dryRun map[string]any
	if err := json.Unmarshal(parsed.Result, &dryRun); err != nil {
		t.Fatal(err)
	}
	if score, present := dryRun["score"]; !present || score != nil {
		t.Errorf("dry run result = %s", parsed.Result)
	}
}

func TestThreshold(t *testing.T) {
	args := []string{"-c", "Calc", "-t", "CalcTest", "--include-mutators", "ArithmeticOperator"}
	result := runCommand(t, calcOrg(), append(args, "--threshold", "67")...)
	if result.exit != 1 || !strings.HasSuffix(result.stderr, "Error (ThresholdNotMetError): Mutation score 66.66666666666666% is below the required threshold of 67%\n") {
		t.Errorf("exit = %d, stderr = %q", result.exit, result.stderr)
	}
	if !strings.Contains(result.stdout, "Mutation score: 66.66666666666666%\n") || strings.Contains(result.stdout, "sponsor") {
		t.Errorf("stdout =\n%s", result.stdout)
	}
	if _, err := os.Stat(filepath.Join("mutations", "index.html")); err != nil {
		t.Errorf("the report was not written before the threshold was checked: %v", err)
	}

	if result := runCommand(t, calcOrg(), append(args, "--threshold", "66")...); result.exit != 0 {
		t.Errorf("a score above the threshold: exit = %d, stderr = %q", result.exit, result.stderr)
	}

	result = runCommand(t, calcOrg(), append(args, "--threshold", "100", "--json")...)
	parsed := parseEnvelope(t, result.stdout)
	if result.exit != 1 || parsed.Name != "ThresholdNotMetError" || parsed.ExitCode != 1 || parsed.Status != 1 {
		t.Errorf("exit = %d, stdout = %s", result.exit, result.stdout)
	}
}

func TestThresholdOfTheConfigFile(t *testing.T) {
	org := calcOrg()
	work := filepath.Join(t.TempDir(), "project-work")
	if err := os.MkdirAll(filepath.Join(work, "mutations"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)
	config := `{"threshold": 90, "mutators": {"include": ["ArithmeticOperator"]}}`
	if err := os.WriteFile(".mutation-testing.json", []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	result := runCommand(t, org, "-c", "Calc", "-t", "CalcTest")
	if result.exit != 1 || !strings.Contains(result.stderr, "is below the required threshold of 90%") || !strings.Contains(result.stdout, "3 mutations generated") {
		t.Errorf("exit = %d, stderr = %q, stdout =\n%s", result.exit, result.stderr, result.stdout)
	}
}

func TestErrorsOfTheRun(t *testing.T) {
	cases := []struct {
		name       string
		prepare    func(org *sfapitest.Org)
		args       []string
		wantStderr string
		wantStdout string
	}{
		{
			name:       "the class to mutate does not exist",
			args:       []string{"-c", "Nope", "-t", "CalcTest"},
			wantStderr: "Error (ApexClassNotFoundError): Apex class 'Nope' not found.\n",
		},
		{
			name:       "no test class can be used",
			args:       []string{"-c", "Calc", "-t", "Missing"},
			wantStderr: "Warning: Skipping test class 'Missing': it could not be found on this org.\nError (NoUsableTestClassError): No usable Apex test class remains in the perimeter for 'Calc'. The following test class(es) were skipped:\nSkipping test class 'Missing': it could not be found on this org.\n",
		},
		{
			name:       "a test suite does not exist",
			args:       []string{"-c", "Calc", "--test-suite", "Nightly"},
			wantStderr: "Error (1): Apex test suite 'Nightly' not found. Apex test suite names are case-sensitive — check the exact spelling in Setup > Apex Test Suites.\n",
		},
		{
			name:       "the class name is not an identifier",
			args:       []string{"-c", "Calc' OR Name != '", "-t", "CalcTest"},
			wantStderr: "Error (1): Invalid Apex class name: 'Calc' OR Name != ''. An Apex class name starts with a letter and contains only letters, digits and underscores.\n",
		},
		{
			name:       "an invalid skip pattern",
			args:       []string{"-c", "Calc", "-t", "CalcTest", "-s", "("},
			wantStderr: "Error (1): Invalid skip pattern '(': error parsing regexp: missing closing ): `(`\n",
		},
		{
			name:       "an invalid line range",
			args:       []string{"-c", "Calc", "-t", "CalcTest", "-l", "5-2"},
			wantStderr: "Error (1): Invalid line range '5-2': start must be less than or equal to end\n",
		},
		{
			name: "the class does not compile",
			prepare: func(org *sfapitest.Org) {
				org.CompileProblem = func(*sfapitest.Class, string) (string, bool) { return "Invalid type: Helper", true }
			},
			args:       []string{"-c", "Calc", "-t", "CalcTest"},
			wantStdout: "Verifying \"Calc\" apex class compilation... done\n",
			wantStderr: "Error (1): The Apex class 'Calc' does not compile on the target org. This can happen when a dependency was modified after the class was last deployed. Fix compilation errors before running mutation testing.\\nError: Deployment failed:\n[Calc:1:1] Invalid type: Helper\n",
		},
		{
			name: "a test fails before any mutation",
			prepare: func(org *sfapitest.Org) {
				org.RunTests = func(*sfapitest.Org, sfapi.TestRequest) []sfapitest.TestOutcome {
					return []sfapitest.TestOutcome{{ClassName: "CalcTest", MethodName: "adds", Outcome: "Fail"}}
				}
			},
			args:       []string{"-c", "Calc", "-t", "CalcTest"},
			wantStdout: "Executing \"CalcTest\" tests to get coverage... done\n",
			wantStderr: "Error (1): Original tests failed! Cannot proceed with mutation testing.\nTest outcome: Failed\nFailing tests: 1\n\n",
		},
		{
			name: "no line is covered",
			prepare: func(org *sfapitest.Org) {
				org.RunTests = func(*sfapitest.Org, sfapi.TestRequest) []sfapitest.TestOutcome {
					return []sfapitest.TestOutcome{{ClassName: "CalcTest", MethodName: "adds", Outcome: "Pass"}}
				}
			},
			args:       []string{"-c", "Calc", "-t", "CalcTest"},
			wantStdout: "Skipping test class 'CalcTest': it contributed no covered lines.... done\n",
			wantStderr: "Error (1): No test coverage found for 'Calc'. Ensure 'CalcTest' tests exercise the code you want to mutation test.\n",
		},
		{
			name:       "no mutation is generated",
			args:       []string{"-c", "Calc", "-t", "CalcTest", "--include-mutators", "Switch"},
			wantStdout: "Generating mutants for \"Calc\" ApexClass... 0 mutations generated\n",
			wantStderr: "Error (1): No mutations could be generated for 'Calc'. 1 line(s) covered but no mutable patterns found.\n",
		},
		{
			name:       "an unknown mutator name gives a warning",
			args:       []string{"-c", "Calc", "-t", "CalcTest", "--include-mutators", "Bogus"},
			wantStderr: "Warning: Unknown mutator name: 'bogus' — skipping\nError (1): All mutators have been excluded by configuration\n",
			wantStdout: "Generating mutants for \"Calc\" ApexClass... Error\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			org := calcOrg()
			if c.prepare != nil {
				c.prepare(org)
			}
			result := runCommand(t, org, c.args...)
			if result.exit != 1 {
				t.Errorf("exit = %d", result.exit)
			}
			if result.stderr != c.wantStderr {
				t.Errorf("stderr = %q\n   want %q", result.stderr, c.wantStderr)
			}
			if !strings.Contains(result.stdout, c.wantStdout) {
				t.Errorf("stdout lacks %q:\n%s", c.wantStdout, result.stdout)
			}
		})
	}
}

func TestSynchronousFallbackIsReportedOnce(t *testing.T) {
	org := calcOrg()
	org.SyncError = &sfapi.APIError{Status: 403, ErrorCode: "INSUFFICIENT_ACCESS", Message: "insufficient access rights\non cross-reference id"}
	result := runCommand(t, org, "-c", "Calc", "-t", "CalcTest", "--include-mutators", "ArithmeticOperator")
	if result.exit != 0 {
		t.Fatalf("exit = %d, stderr = %q", result.exit, result.stderr)
	}
	want := "Executing \"CalcTest\" tests to get coverage...\nSynchronous test execution is unavailable (insufficient access rights on cross-reference id). Falling back to the asynchronous transport.\nExecuting \"CalcTest\" tests to get coverage... Original tests passed\n"
	if !strings.Contains(result.stdout, want) || strings.Count(result.stdout, "Synchronous test execution is unavailable") != 1 {
		t.Errorf("stdout =\n%s", result.stdout)
	}
	if org.AsyncRuns != 4 {
		t.Errorf("asynchronous runs = %d, want 4", org.AsyncRuns)
	}
}

func TestSkippedSuiteClassNamesItsSuite(t *testing.T) {
	org := calcOrg()
	org.Suites = map[string][]string{"Nightly": {"CalcTest", "Gone"}}
	result := runCommand(t, org, "-c", "Calc", "--test-suite", "Nightly", "--dry-run")
	if result.exit != 0 || result.stderr != "Warning: Skipping test class 'Gone' (contributed by test suite 'Nightly'): it could not be found on this org.\n" {
		t.Errorf("exit = %d, stderr = %q", result.exit, result.stderr)
	}
	if !strings.HasPrefix(result.stdout, "Running dry run mutation testing for \"Calc\" with test class(es) \"CalcTest, Gone\"\n") {
		t.Errorf("stdout =\n%s", result.stdout)
	}
}

func TestFlagErrors(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"-t", "T"}, "The following error occurred:\n  Missing required flag apex-class"},
		{[]string{"-c", "A"}, "The following error occurred:\n  At least one of the following must be provided: --test-class, --test-suite"},
		{[]string{"-c", "A", "-t", "T", "--include-mutators", "x", "y", "--exclude-mutators", "z"}, "The following errors occurred:\n  --exclude-mutators=z cannot also be provided when using --include-mutators\n  --include-mutators=x,y cannot also be provided when using --exclude-mutators"},
		{[]string{"-c", "A", "-t", "T", "--include-test-methods", "a", "--exclude-test-methods", "b"}, "The following errors occurred:\n  --exclude-test-methods=b cannot also be provided when using --include-test-methods\n  --include-test-methods=a cannot also be provided when using --exclude-test-methods"},
		{[]string{"-c", "A", "-t", "T", "--threshold", "x"}, "Parsing --threshold \n\tExpected an integer but received: x"},
		{[]string{"-c", "A", "-t", "T", "--threshold", "1.5"}, "Parsing --threshold \n\tExpected an integer but received: 1.5"},
		{[]string{"-c", "A", "-t", "T", "--threshold=-1"}, "Parsing --threshold \n\tExpected an integer greater than or equal to 0 but received: -1"},
		{[]string{"-c", "A", "-t", "T", "--threshold", "101"}, "Parsing --threshold \n\tExpected an integer less than or equal to 100 but received: 101"},
		{[]string{"-c", "A", "-t", "T", "-r", "nowhere"}, "Parsing --report-dir \n\tNo directory found at nowhere"},
		{[]string{"-c", "A", "-t", "T", "-r", file}, "Parsing --report-dir \n\t" + file + " exists but is not a directory"},
		{[]string{"-c", "A", "-t", "T", "--config-file", "nope.json"}, "Parsing --config-file \n\tNo file found at nope.json"},
		{[]string{"-c", "A", "-t", "T", "--config-file", "mutations"}, "Parsing --config-file \n\tmutations exists but is not a file"},
		{[]string{"-c", "A", "-t", "T", "--bogus"}, "Nonexistent flag: --bogus"},
		{[]string{"-c", "A", "-t", "T", "-x"}, "Nonexistent flag: -x"},
		{[]string{"-c", "A", "-t", "T", "--threshold"}, "Flag --threshold expects a value"},
		{[]string{"-t", "T", "-c"}, "Flag --apex-class expects a value"},
		{[]string{"extra", "-c", "A", "-t", "T"}, "Unexpected argument: extra"},
	}
	for _, c := range cases {
		org := calcOrg()
		result := runCommand(t, org, c.args...)
		if want := "Error (2): " + c.want + "\nSee more help with --help\n"; result.exit != 2 || result.stderr != want || result.stdout != "" {
			t.Errorf("%v: exit = %d, stdout = %q, stderr = %q\nwant %q", c.args, result.exit, result.stdout, result.stderr, want)
		}
		if len(org.Log) != 0 {
			t.Errorf("%v: the org was called: %q", c.args, org.Log)
		}
	}

	result := runCommand(t, calcOrg(), "-c", "A", "--bogus", "--json")
	if parsed := parseEnvelope(t, result.stdout); result.exit != 2 || parsed.ExitCode != 2 || parsed.Message != "Nonexistent flag: --bogus\nSee more help with --help" || result.stderr != "" {
		t.Errorf("exit = %d, stdout = %s", result.exit, result.stdout)
	}
}

func TestMissingDefaultReportDirectoryIsReportedBeforeTheRun(t *testing.T) {
	org := calcOrg()
	// runCommand creates the directory only in a working directory it
	// made itself; this one has the suffix it looks for and no directory.
	work := filepath.Join(t.TempDir(), "empty-work")
	if err := os.Mkdir(work, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(work)
	result := runCommand(t, org, "-c", "Calc", "-t", "CalcTest")
	want := "Error (2): Parsing --report-dir \n\tNo directory found at mutations\nSee more help with --help\n"
	if result.exit != 2 || result.stderr != want || result.stdout != "" {
		t.Errorf("exit = %d, stdout = %q, stderr = %q", result.exit, result.stdout, result.stderr)
	}
	if len(org.Log) != 0 {
		t.Errorf("the org was called: %q", org.Log)
	}
	// The other flag errors are reported first.
	if result := runCommand(t, org, "-c", "Calc"); !strings.Contains(result.stderr, "At least one of the following must be provided") {
		t.Errorf("stderr = %q", result.stderr)
	}

	if err := os.WriteFile("mutations", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	result = runCommand(t, org, "-c", "Calc", "-t", "CalcTest")
	want = "Error (2): Parsing --report-dir \n\tmutations exists but is not a directory\nSee more help with --help\n"
	if result.exit != 2 || result.stderr != want {
		t.Errorf("a file named mutations: exit = %d, stderr = %q", result.exit, result.stderr)
	}
}

func TestMultipleValueFlags(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"-t", "CalcTest", "Other"}, `"CalcTest, Other"`},
		{[]string{"-t", "CalcTest,Other", "-t", "calctest"}, `"CalcTest, Other"`},
		{[]string{"-t", " CalcTest , 'Other' "}, `"CalcTest, Other"`},
		{[]string{"--test-class=CalcTest", "-d", "-t", "Other"}, `"CalcTest, Other"`},
		{[]string{"-t", "CalcTest", "Other", "--lines", "1-2", "3"}, `"CalcTest, Other"`},
	}
	for _, c := range cases {
		org := calcOrg()
		org.AddClass("Other", "@IsTest class Other {}")
		result := runCommand(t, org, append([]string{"-c", "Calc", "--dry-run"}, c.args...)...)
		if !strings.Contains(result.stdout, "with test class(es) "+c.want+"\n") {
			t.Errorf("%v: stdout =\n%s%s", c.args, result.stdout, result.stderr)
		}
	}

	result := runCommand(t, calcOrg(), "-c", "Calc", "-t", "CalcTest,,Other")
	if result.exit != 1 || !strings.HasPrefix(result.stderr, "Error (1): ") || !strings.Contains(result.stderr, "blank") && !strings.Contains(result.stderr, "empty") {
		t.Errorf("a blank test class name: exit = %d, stderr = %q", result.exit, result.stderr)
	}
}

func TestExpandMultiple(t *testing.T) {
	flags := defineFlags()
	got := expandMultiple([]string{"-c", "A", "-t", "T1", "T2", "-d", "--lines=1", "2", "--include-mutators", "x", "y", "--", "z"}, flags)
	want := []string{"-c", "A", "-t", "T1", "--test-class", "T2", "-d", "--lines=1", "--lines", "2", "--include-mutators", "x", "--include-mutators", "y", "--", "z"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expanded = %q", got)
	}
}

func TestMissingOrg(t *testing.T) {
	for _, name := range []string{sfplugin.EnvInstanceURL, sfplugin.EnvAccessToken} {
		t.Setenv(name, "")
	}
	var stdout, stderr bytes.Buffer
	exit := Run([]string{"apex", "mutation", "test", "run", "-c", "A", "-t", "T", "-r", t.TempDir()}, &stdout, &stderr)
	if exit != 1 || stderr.String() != "Error (1): No default environment found. Use -o or --target-org to specify an environment.\n" {
		t.Errorf("exit = %d, stderr = %q", exit, stderr.String())
	}
}

func TestHelp(t *testing.T) {
	t.Setenv(sfplugin.EnvBinName, "sf")
	for _, args := range [][]string{{"apex", "mutation", "test", "run", "--help"}, {"apex:mutation:test:run", "-h"}} {
		var stdout, stderr bytes.Buffer
		if exit := Run(args, &stdout, &stderr); exit != 0 || stderr.Len() != 0 {
			t.Fatalf("exit = %d, stderr = %q", exit, stderr.String())
		}
		help := stdout.String()
		for _, want := range []string{
			"Evaluate test coverage quality by injecting mutations and measuring test detection rates\n\nUSAGE\n  $ sf apex mutation test run [flags]\n\nFLAGS\n  -c, --apex-class=<value>               (required) Apex class name to mutate\n  -d, --dry-run ",
			"  -r, --report-dir=<value>               [default: mutations] Path to the directory",
			"  -t, --test-class=<value>...  ",
			"\nGLOBAL FLAGS\n      --json  Format output as json.\n",
			"\nDESCRIPTION\n  The Apex Mutation Testing plugin helps evaluate",
			"\nEXAMPLES\n  Run mutation testing on a class with its test file:\n\n    $ sf apex mutation test run --apex-class MyClass --test-class MyClassTest\n",
		} {
			if !strings.Contains(help, want) {
				t.Errorf("the help lacks %q:\n%s", want, help)
			}
		}
	}
}

func TestUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if exit := Run([]string{"apex", "mutation", "run", "-c", "A"}, &stdout, &stderr); exit != 2 || stderr.String() != "Error (2): \"apex mutation run\" is not a command of the apex-mutation-testing plugin.\n" {
		t.Errorf("exit = %d, stderr = %q", exit, stderr.String())
	}
}

func TestManifestIsValid(t *testing.T) {
	manifest := Manifest()
	if err := manifest.Validate(); err != nil {
		t.Fatal(err)
	}
	if manifest.Name != "apex-mutation-testing" || manifest.Version != Version || len(manifest.Commands) != 1 {
		t.Errorf("manifest = %+v", manifest)
	}
	command := manifest.Commands[0]
	if command.ID != "apex mutation test run" || command.OrgRequirement() != sfplugin.OrgRequired || command.Summary == "" || command.Summary == "summary" {
		t.Errorf("command = %+v", command)
	}
}

// The binary test builds the plugin and runs it as force does.
func TestBinaryAnswersTheManifestRequest(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the plugin")
	}
	binary := filepath.Join(t.TempDir(), "apex-mutation-testing")
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Dir = ".."
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, output)
	}
	output, err := exec.Command(binary, "sf-plugin-manifest").Output()
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := sfplugin.ParseManifest(output)
	if err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
	if !reflect.DeepEqual(manifest, Manifest()) {
		t.Errorf("manifest = %+v", manifest)
	}

	run := exec.Command(binary, "apex", "mutation", "test", "run", "-c", "A")
	var stderr bytes.Buffer
	run.Stderr = &stderr
	err = run.Run()
	var exitErr *exec.ExitError
	if !strings.Contains(stderr.String(), "At least one of the following must be provided: --test-class, --test-suite") {
		t.Errorf("stderr = %q", stderr.String())
	}
	if ok := err != nil && reflect.TypeOf(err) == reflect.TypeOf(exitErr); !ok || err.(*exec.ExitError).ExitCode() != 2 {
		t.Errorf("err = %v", err)
	}
}
