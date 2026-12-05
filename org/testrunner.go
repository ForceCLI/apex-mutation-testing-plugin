package org

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ForceCLI/apex-mutation-testing-plugin/service"
	"github.com/ForceCLI/apex-mutation-testing-plugin/sfapi"
)

const (
	outcomePass        = "Pass"
	outcomeFail        = "Fail"
	outcomeCompileFail = "CompileFail"
	outcomeSkip        = "Skip"

	// compileMethodName is the method name an asynchronous run reports
	// for a test class that does not compile.
	compileMethodName = "<compile>"

	// The org records test setup methods separately from API version 61.
	minVersionWithTestSetup = 61.0

	queryRecordLimit = 500

	defaultTestPollInterval = time.Second
	defaultTestPollTimeout  = 4 * time.Hour
)

var finishedRunStatuses = map[string]bool{"Aborted": true, "Failed": true, "Completed": true, "Passed": true, "Skipped": true}

// Error codes of a synchronous run that mean the user lacks the permission
// to run tests synchronously.  A later synchronous run would fail the same
// way.
var permanentSyncErrorCodes = map[string]bool{"INSUFFICIENT_ACCESS_OR_READONLY": true, "INSUFFICIENT_ACCESS": true}

// testRow is the outcome of one test method or test setup method.
type testRow struct {
	classID    string
	className  string
	methodName string
	// methodMissing is true when the org reported no method name.
	methodMissing bool
	outcome       string
	message       string
	runTime       float64
	isTestSetup   bool
	coverage      []service.TestMethodCoverage
}

// testResult is a test run in the shape both kinds of run are mapped to.
type testResult struct {
	outcome  string
	testsRan int
	failing  int
	tests    []testRow
	setup    []testRow
	// classCoverage is nil when coverage was not requested.
	classCoverage []service.ClassCoverage
}

// TestRunner runs Apex tests.  A run of one class uses the synchronous
// resource of the Tooling API, and the asynchronous resource when the
// synchronous one fails; a run of several classes uses the asynchronous
// resource.  Both stop at the first failing test.
type TestRunner struct {
	conn sfapi.Conn
	// OnSyncFallback is called the first time a synchronous run fails and
	// is run again asynchronously.  It may be nil.
	OnSyncFallback func(err error)
	// PollInterval and PollTimeout set how an asynchronous run is polled.
	// Zero selects 1 second and 4 hours.
	PollInterval time.Duration
	PollTimeout  time.Duration

	sleep                func(time.Duration)
	now                  func() time.Time
	syncFallbackReported bool
	syncDisabled         bool
	maxAPIVersion        string
}

func NewTestRunner(conn sfapi.Conn) *TestRunner {
	return &TestRunner{conn: conn, sleep: time.Sleep, now: time.Now}
}

// BaselineResult is the outcome of the run of the test classes with
// coverage.
type BaselineResult struct {
	Outcome            string
	TestsRan           int
	CompileFailures    []service.BaselineCompileFailure
	OtherFailureCount  int
	TestMethodsPerLine *service.LineTests
}

// TestMethodsPerLines runs the test classes with coverage and returns, for
// each covered line of the class under test, the tests that cover it.
func (r *TestRunner) TestMethodsPerLines(testClassNames []string, strategy service.CoverageStrategy) (*BaselineResult, error) {
	items := make([]sfapi.TestItem, len(testClassNames))
	for index, name := range testClassNames {
		items[index] = sfapi.TestItem{ClassName: name}
	}
	result, err := r.runTests(items, true)
	if err != nil {
		return nil, err
	}
	baseline := &BaselineResult{Outcome: result.outcome}
	var executed []testRow
	baseline.CompileFailures, baseline.OtherFailureCount, executed, baseline.TestsRan = partitionOutcomes(result.tests, result.setup)
	result.tests = executed
	baseline.TestMethodsPerLine = strategy.TestMethodsPerLine(toRunResult(result))
	return baseline, nil
}

// RunTestMethods runs the test methods without coverage.
func (r *TestRunner) RunTestMethods(tests *service.TestSet) (*service.TestRunResult, error) {
	if tests == nil {
		// The text is the one upstream fails with when a mutation has no
		// test set.  Mutations are generated on covered lines only, so a
		// run does not reach this.
		return nil, errors.New("ids is not iterable")
	}
	var items []sfapi.TestItem
	for _, item := range service.ToTestItems(tests.IDs()) {
		items = append(items, sfapi.TestItem{ClassName: item.ClassName, TestMethods: item.TestMethods})
	}
	result, err := r.runTests(items, false)
	if err != nil {
		return nil, err
	}
	return toRunResult(result), nil
}

func toRunResult(result *testResult) *service.TestRunResult {
	run := &service.TestRunResult{Outcome: result.outcome, ClassCoverage: result.classCoverage, Tests: []service.TestMethodResult{}}
	for _, row := range result.tests {
		run.Tests = append(run.Tests, service.TestMethodResult{ClassName: row.className, MethodName: row.methodName, Outcome: row.outcome, Coverage: row.coverage})
	}
	return run
}

func testMethodIdentity(className, methodName string) string {
	return strings.ToLower(className + "." + methodName)
}

// partitionOutcomes sorts the rows of the baseline run.  A test setup
// method is not a test: it is not counted and gives no coverage.  A row
// with the outcome CompileFail records that its class does not compile and
// is not counted as a failure.
func partitionOutcomes(tests, setup []testRow) (compileFailures []service.BaselineCompileFailure, otherFailureCount int, executed []testRow, testsRan int) {
	setupIDs := map[string]bool{}
	for _, row := range setup {
		setupIDs[testMethodIdentity(row.className, row.methodName)] = true
	}
	compileFailures = []service.BaselineCompileFailure{}
	failed := map[string]bool{}
	for _, row := range tests {
		if setupIDs[testMethodIdentity(row.className, row.methodName)] {
			continue
		}
		testsRan++
		if row.outcome == outcomeCompileFail {
			if key := strings.ToLower(row.className); !failed[key] {
				failed[key] = true
				compileFailures = append(compileFailures, service.BaselineCompileFailure{ClassName: row.className, Message: row.message})
			}
			continue
		}
		if row.outcome != outcomePass {
			otherFailureCount++
		}
		executed = append(executed, row)
	}
	return compileFailures, otherFailureCount, executed, testsRan
}

func (r *TestRunner) runTests(items []sfapi.TestItem, withCoverage bool) (*testResult, error) {
	if len(items) != 1 || r.syncDisabled {
		return r.runAsynchronous(items, withCoverage)
	}
	result, err := r.runSynchronous(items, withCoverage)
	if err == nil {
		return result, nil
	}
	var apiErr *sfapi.APIError
	if errors.As(err, &apiErr) && permanentSyncErrorCodes[apiErr.ErrorCode] {
		r.syncDisabled = true
	}
	result, asyncErr := r.runAsynchronous(items, withCoverage)
	if !r.syncFallbackReported {
		r.syncFallbackReported = true
		if r.OnSyncFallback != nil {
			r.OnSyncFallback(err)
		}
	}
	return result, asyncErr
}

func deref[T any](value *T) (result T) {
	if value != nil {
		return *value
	}
	return result
}

func (r *TestRunner) runSynchronous(items []sfapi.TestItem, withCoverage bool) (*testResult, error) {
	response, err := r.conn.RunTestsSynchronous(sfapi.TestRequest{Tests: items, SkipCodeCoverage: !withCoverage, MaxFailedTests: 0})
	if err != nil {
		return nil, err
	}
	result := &testResult{outcome: "Passed", testsRan: response.NumTestsRun, failing: len(response.Failures)}
	if len(response.Failures) > 0 {
		result.outcome = "Failed"
	}
	var classIDs []string
	seen := map[string]bool{}
	add := func(item sfapi.SyncTestMethod, outcome, separator string) {
		className := item.Name
		if namespace := deref(item.Namespace); namespace != "" {
			className = namespace + separator + item.Name
		}
		if !seen[item.ID] {
			seen[item.ID] = true
			classIDs = append(classIDs, item.ID)
		}
		row := testRow{classID: item.ID, className: className, outcome: outcome, message: deref(item.Message), runTime: deref(item.Time)}
		if item.MethodName == nil {
			row.methodMissing = true
			row.methodName = "null"
		} else {
			row.methodName = *item.MethodName
		}
		result.tests = append(result.tests, row)
	}
	for _, item := range response.Successes {
		add(item, outcomePass, ".")
	}
	for _, item := range response.Failures {
		add(item, outcomeFail, "__")
	}
	if withCoverage {
		if err := r.addCoverage(r.conn, classIDs, result); err != nil {
			return nil, err
		}
	}
	normalizeSyncCompileFailure(result)
	return result, nil
}

// normalizeSyncCompileFailure rewrites the result of a synchronous run of a
// test class that does not compile into the result an asynchronous run
// gives.  The synchronous resource reports such a class as one failure
// without a method name, with a run time of -1, and with no test run.
func normalizeSyncCompileFailure(result *testResult) {
	if len(result.tests) != 1 {
		return
	}
	row := &result.tests[0]
	if !row.methodMissing || row.runTime != -1 || result.testsRan != 0 || result.failing != 1 {
		return
	}
	row.outcome = outcomeCompileFail
	row.methodName = compileMethodName
	row.methodMissing = false
	result.failing = 0
}

func (r *TestRunner) supportsTestSetup() (bool, error) {
	if r.maxAPIVersion == "" {
		version, err := r.conn.MaxAPIVersion()
		if err != nil {
			return false, errors.New("Error retrieving max api version")
		}
		r.maxAPIVersion = version
	}
	number, _ := strconv.ParseFloat(r.maxAPIVersion, 64)
	return number >= minVersionWithTestSetup, nil
}

func (r *TestRunner) runAsynchronous(items []sfapi.TestItem, withCoverage bool) (*testResult, error) {
	if items == nil {
		items = []sfapi.TestItem{}
	}
	runID, err := r.conn.RunTestsAsynchronous(sfapi.TestRequest{Tests: items, TestLevel: "RunSpecifiedTests", SkipCodeCoverage: !withCoverage, MaxFailedTests: 0})
	if err != nil {
		return nil, err
	}
	hasTestSetup, err := r.supportsTestSetup()
	if err != nil {
		return nil, err
	}
	interval, timeout := r.PollInterval, r.PollTimeout
	if interval == 0 {
		interval = defaultTestPollInterval
	}
	if timeout == 0 {
		timeout = defaultTestPollTimeout
	}
	summaryFields := "AsyncApexJobId, Status, ClassesCompleted, ClassesEnqueued, MethodsEnqueued, StartTime, EndTime, TestTime, UserId"
	if hasTestSetup {
		summaryFields = "AsyncApexJobId, Status, ClassesCompleted, ClassesEnqueued, MethodsEnqueued, StartTime, EndTime, TestTime, TestSetupTime, UserId"
	}
	deadline := r.now().Add(timeout)
	var status string
	var queueItems []sfapi.Record
	for {
		summaries, err := r.conn.ToolingQuery(fmt.Sprintf("SELECT %s FROM ApexTestRunResult WHERE AsyncApexJobId = '%s'", summaryFields, runID))
		if err != nil {
			return nil, err
		}
		if len(summaries) == 0 {
			return nil, fmt.Errorf("No test run summary found for test run ID: %s", runID)
		}
		status = text(summaries[0], "Status")
		queueItems, err = r.conn.ToolingQuery(fmt.Sprintf("SELECT Id, Status, ApexClassId, TestRunResultId, ParentJobId FROM ApexTestQueueItem WHERE ParentJobId = '%s'", runID))
		if err != nil {
			return nil, err
		}
		if len(queueItems) == 0 {
			return nil, fmt.Errorf("No test queue items found for test run ID: %s", runID)
		}
		if finishedRunStatuses[status] {
			break
		}
		if r.now().After(deadline) {
			return nil, fmt.Errorf("Test run %s did not finish within %s (last status: %s)", runID, timeout, status)
		}
		r.sleep(interval)
	}

	// The results are read with the highest API version of the org when
	// the version of the connection has no test setup fields.
	conn := r.conn
	if current, _ := strconv.ParseFloat(r.conn.APIVersion(), 64); current < minVersionWithTestSetup {
		conn = r.conn.WithAPIVersion(r.maxAPIVersion)
	}
	var queueItemIDs []string
	for _, item := range queueItems {
		// A queue item without a class is a flow test.
		if item["ApexClassId"] != nil {
			queueItemIDs = append(queueItemIDs, text(item, "Id"))
		}
	}
	resultFields := "Id, QueueItemId, StackTrace, Message, RunTime, TestTimestamp, AsyncApexJobId, MethodName, Outcome, ApexLogId, ApexClass.Id, ApexClass.Name, ApexClass.NamespacePrefix"
	if hasTestSetup {
		resultFields = "Id, QueueItemId, StackTrace, Message, RunTime, TestTimestamp, AsyncApexJobId, MethodName, Outcome, ApexLogId, IsTestSetup, ApexClass.Id, ApexClass.Name, ApexClass.NamespacePrefix"
	}
	records, err := queryByIDs(conn, "SELECT "+resultFields+" FROM ApexTestResult WHERE QueueItemId IN (%s)", queueItemIDs)
	if err != nil {
		return nil, err
	}

	result := &testResult{testsRan: len(records)}
	passed := 0
	var classIDs []string
	seen := map[string]bool{}
	for _, record := range records {
		outcome := text(record, "Outcome")
		switch outcome {
		case outcomePass:
			passed++
		case outcomeFail, outcomeCompileFail:
			result.failing++
		}
		class, _ := record["ApexClass"].(map[string]any)
		classID := text(class, "Id")
		if !seen[classID] {
			seen[classID] = true
			classIDs = append(classIDs, classID)
		}
		className := text(class, "Name")
		if namespace := text(class, "NamespacePrefix"); namespace != "" {
			className = namespace + "." + className
		}
		runTime, _ := record["RunTime"].(float64)
		isTestSetup, _ := record["IsTestSetup"].(bool)
		row := testRow{classID: classID, className: className, outcome: outcome, message: text(record, "Message"), runTime: runTime, isTestSetup: isTestSetup}
		if methodName, ok := record["MethodName"].(string); ok {
			row.methodName = methodName
		} else {
			row.methodMissing = true
			row.methodName = "null"
		}
		result.tests = append(result.tests, row)
	}
	result.outcome = status
	switch {
	case result.failing > 0:
		result.outcome = "Failed"
	case passed == 0:
		result.outcome = "Skipped"
	case status == "Completed":
		result.outcome = "Passed"
	}
	if withCoverage {
		if err := r.addCoverage(r.conn, classIDs, result); err != nil {
			return nil, err
		}
	}
	var tests []testRow
	for _, row := range result.tests {
		if row.isTestSetup {
			result.setup = append(result.setup, row)
		} else {
			tests = append(tests, row)
		}
	}
	result.tests = tests
	return result, nil
}

// queryByIDs runs the query once for each 500 ids and returns the records
// of all the queries.  template has one "%s" for the list of ids.
func queryByIDs(conn sfapi.Conn, template string, ids []string) ([]sfapi.Record, error) {
	var records []sfapi.Record
	for start := 0; start < len(ids); start += queryRecordLimit {
		quoted := make([]string, 0, queryRecordLimit)
		for _, id := range ids[start:min(start+queryRecordLimit, len(ids))] {
			quoted = append(quoted, "'"+id+"'")
		}
		page, err := conn.ToolingQuery(fmt.Sprintf(template, strings.Join(quoted, ",")))
		if err != nil {
			return nil, err
		}
		records = append(records, page...)
	}
	return records, nil
}

func coveredLines(record sfapi.Record) []int {
	coverage, _ := record["Coverage"].(map[string]any)
	values, ok := coverage["coveredLines"].([]any)
	if !ok {
		return nil
	}
	lines := make([]int, 0, len(values))
	for _, value := range values {
		if number, ok := value.(float64); ok {
			lines = append(lines, int(number))
		}
	}
	return lines
}

// addCoverage reads the coverage each test method recorded and the
// aggregate coverage of the classes those tests covered.  When no test
// recorded coverage, which is the case in an org that stores aggregate
// coverage only, it reads the aggregate coverage of every class.
func (r *TestRunner) addCoverage(conn sfapi.Conn, testClassIDs []string, result *testResult) error {
	records, err := queryByIDs(conn, "SELECT ApexTestClassId, ApexClassOrTrigger.Id, ApexClassOrTrigger.Name, TestMethodName, NumLinesCovered, NumLinesUncovered, Coverage FROM ApexCodeCoverage WHERE ApexTestClassId IN (%s)", testClassIDs)
	if err != nil {
		return err
	}
	type covered struct {
		coverage service.TestMethodCoverage
		classID  string
	}
	perTest := map[string][]covered{}
	for _, record := range records {
		target, _ := record["ApexClassOrTrigger"].(map[string]any)
		key := text(record, "ApexTestClassId") + "-" + display(record, "TestMethodName")
		perTest[key] = append(perTest[key], covered{
			coverage: service.TestMethodCoverage{ClassName: text(target, "Name"), TestMethodName: text(record, "TestMethodName"), CoveredLines: coveredLines(record)},
			classID:  text(target, "Id"),
		})
	}
	var coveredClassIDs []string
	seen := map[string]bool{}
	for index := range result.tests {
		row := &result.tests[index]
		methodKey := row.methodName
		if row.methodMissing {
			methodKey = "null"
		}
		for _, each := range perTest[row.classID+"-"+methodKey] {
			row.coverage = append(row.coverage, each.coverage)
			if !seen[each.classID] {
				seen[each.classID] = true
				coveredClassIDs = append(coveredClassIDs, each.classID)
			}
		}
	}
	var aggregates []sfapi.Record
	if len(coveredClassIDs) == 0 {
		aggregates, err = conn.ToolingQuery("SELECT ApexClassOrTrigger.Id, ApexClassOrTrigger.Name, NumLinesCovered, NumLinesUncovered, Coverage FROM ApexCodeCoverageAggregate")
	} else {
		aggregates, err = queryByIDs(conn, "SELECT ApexClassOrTrigger.Id, ApexClassOrTrigger.Name, NumLinesCovered, NumLinesUncovered, Coverage FROM ApexCodeCoverageAggregate WHERE ApexClassorTriggerId IN (%s)", coveredClassIDs)
	}
	if err != nil {
		return err
	}
	result.classCoverage = []service.ClassCoverage{}
	for _, record := range aggregates {
		target, _ := record["ApexClassOrTrigger"].(map[string]any)
		result.classCoverage = append(result.classCoverage, service.ClassCoverage{ClassName: text(target, "Name"), CoveredLines: coveredLines(record)})
	}
	return nil
}
