// Package sfapitest provides an in-memory org for tests: it holds Apex
// classes and test suites, accepts class deployments, and answers test
// runs from a callback.
package sfapitest

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/ForceCLI/apex-mutation-testing-plugin/sfapi"
)

// Class is an Apex class of the fake org.
type Class struct {
	ID        string
	Name      string
	Namespace string
	Body      string
}

// TestOutcome is the outcome of one test method in a test run.
type TestOutcome struct {
	ClassName  string
	MethodName string
	// Outcome is "Pass", "Fail", "CompileFail" or "Skip".
	Outcome     string
	Message     string
	IsTestSetup bool
	// Coverage maps the name of a class to the lines of it this test
	// covered.  It is recorded when the run asks for coverage.
	Coverage map[string][]int
}

// Org is a fake org.  Its fields may be set before use; its methods may be
// called from several goroutines.
type Org struct {
	mutex sync.Mutex

	Classes []*Class
	// Dependencies maps a class id to rows of MetadataComponentDependency.
	Dependencies map[string][]sfapi.Record
	// Suites maps a test suite name to its class names.
	Suites map[string][]string
	// Describes maps an sObject name to its fields.
	Describes map[string][]sfapi.Field
	// AggregateCoverageOnly is the ApexSettings value of the org.  When
	// true the org records no coverage for each test.
	AggregateCoverageOnly bool
	// MaxVersion is the highest API version; "67.0" when empty.
	MaxVersion string
	// Version is the API version of the connection; "67.0" when empty.
	Version string

	// RunTests answers a test run.  It may read the classes of the org
	// through ClassBody.
	RunTests func(org *Org, request sfapi.TestRequest) []TestOutcome
	// SyncError, when not nil, is returned by a synchronous test run.
	SyncError error
	// SyncCompileFailure, when it returns a message for a test class,
	// makes a synchronous run of that class answer as the org does for a
	// test class that does not compile.
	SyncCompileFailure func(className string) (string, bool)
	// CompileProblem, when it returns a problem for a deployed body, makes
	// the deployment fail.
	CompileProblem func(class *Class, body string) (string, bool)
	// RequestStates are the states a ContainerAsyncRequest reports before
	// its final state, one for each retrieve.
	RequestStates []string
	// FinalState overrides the final state of a deployment that compiled.
	FinalState string
	// PendingPolls is the number of times an asynchronous test run is
	// found in progress before it is found completed.
	PendingPolls int
	// Fail, when it returns an error for a call, makes that call fail.
	// The call is written like "query SELECT ...", "create ApexClassMember",
	// "retrieve ContainerAsyncRequest", "delete MetadataContainer",
	// "describe Account", "runTestsSynchronous", "runTestsAsynchronous".
	Fail func(call string) error

	// Log lists the calls made, in the form given to Fail.
	Log []string
	// Deployed lists the bodies deployed, in order.
	Deployed []string
	// TestRequests lists the test runs requested.
	TestRequests []sfapi.TestRequest
	// SyncRuns and AsyncRuns count the test runs of each kind that the
	// org answered.
	SyncRuns  int
	AsyncRuns int

	sequence   int
	containers map[string]bool
	members    map[string]sfapi.Record
	requests   map[string]*deployRequest
	runs       map[string]*testRun
	coverage   []sfapi.Record
	aggregate  map[string]map[int]bool
}

type deployRequest struct {
	record  sfapi.Record
	pending []string
}

type testRun struct {
	id      string
	queue   []sfapi.Record
	results []sfapi.Record
	// pending is the number of polls that still find the run in progress.
	pending int
}

// Conn is a connection to a fake org.
type Conn struct {
	org     *Org
	version string
}

// Conn returns a connection to the org.
func (o *Org) Conn() *Conn {
	version := o.Version
	if version == "" {
		version = "67.0"
	}
	return &Conn{org: o, version: version}
}

// AddClass adds a class and returns it.  Its id is derived from the number
// of classes.
func (o *Org) AddClass(name, body string) *Class {
	class := &Class{ID: fmt.Sprintf("01p%012d", len(o.Classes)+1), Name: name, Body: body}
	o.Classes = append(o.Classes, class)
	return class
}

// ClassBody returns the body of the class without a namespace that has
// the name.
func (o *Org) ClassBody(name string) string {
	if class := o.localClass(name); class != nil {
		return class.Body
	}
	return ""
}

func (o *Org) localClass(name string) *Class {
	for _, class := range o.Classes {
		if class.Namespace == "" && strings.EqualFold(class.Name, name) {
			return class
		}
	}
	return nil
}

func (o *Org) classByID(id string) *Class {
	for _, class := range o.Classes {
		if class.ID == id {
			return class
		}
	}
	return nil
}

func (o *Org) nextID(prefix string) string {
	o.sequence++
	return fmt.Sprintf("%s%012d", prefix, o.sequence)
}

// begin records a call and returns the error configured for it.  The
// caller holds the mutex.
func (o *Org) begin(call string) error {
	o.Log = append(o.Log, call)
	if o.Fail != nil {
		return o.Fail(call)
	}
	return nil
}

var (
	fromPattern    = regexp.MustCompile(`(?i)\bFROM\s+(\w+)`)
	literalPattern = regexp.MustCompile(`'((?:[^'\\]|\\.)*)'`)
)

// literals returns the string literals of the text, unescaped.
func literals(text string) []string {
	var values []string
	for _, match := range literalPattern.FindAllStringSubmatch(text, -1) {
		values = append(values, strings.NewReplacer(`\\`, `\`, `\'`, `'`).Replace(match[1]))
	}
	return values
}

func whereClause(soql string) string {
	_, where, _ := strings.Cut(soql, " WHERE ")
	where, _, _ = strings.Cut(where, " ORDER BY ")
	return where
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func contains(values []string, value string) bool {
	for _, each := range values {
		if each == value {
			return true
		}
	}
	return false
}

func containsFold(values []string, value string) bool {
	for _, each := range values {
		if strings.EqualFold(each, value) {
			return true
		}
	}
	return false
}

func (c *Conn) InstanceURL() string { return "https://fake.example.com" }

func (c *Conn) APIVersion() string { return c.version }

func (c *Conn) WithAPIVersion(version string) sfapi.Conn {
	return &Conn{org: c.org, version: version}
}

func (c *Conn) MaxAPIVersion() (string, error) {
	o := c.org
	o.mutex.Lock()
	defer o.mutex.Unlock()
	if err := o.begin("versions"); err != nil {
		return "", err
	}
	if o.MaxVersion == "" {
		return "67.0", nil
	}
	return o.MaxVersion, nil
}

func (c *Conn) Describe(sobject string) (*sfapi.DescribeResult, error) {
	o := c.org
	o.mutex.Lock()
	defer o.mutex.Unlock()
	if err := o.begin("describe " + sobject); err != nil {
		return nil, err
	}
	fields, ok := o.Describes[sobject]
	if !ok {
		return nil, &sfapi.APIError{Status: 404, ErrorCode: "NOT_FOUND", Message: "The requested resource does not exist"}
	}
	return &sfapi.DescribeResult{Name: sobject, Fields: fields}, nil
}

func (c *Conn) ToolingQuery(soql string) ([]sfapi.Record, error) {
	o := c.org
	o.mutex.Lock()
	defer o.mutex.Unlock()
	if err := o.begin("query " + soql); err != nil {
		return nil, err
	}
	match := fromPattern.FindStringSubmatch(soql)
	if match == nil {
		return nil, &sfapi.APIError{Status: 400, ErrorCode: "MALFORMED_QUERY", Message: "unexpected query: " + soql}
	}
	where := whereClause(soql)
	values := literals(where)
	records := []sfapi.Record{}
	switch match[1] {
	case "ApexClass":
		for _, class := range o.Classes {
			if strings.Contains(where, "NamespacePrefix = ''") && class.Namespace != "" {
				continue
			}
			names := values
			if strings.Contains(where, "NamespacePrefix = ''") {
				names = values[:1]
			}
			if containsFold(names, class.Name) {
				records = append(records, sfapi.Record{"Id": class.ID, "Name": class.Name, "NamespacePrefix": nullable(class.Namespace), "Body": class.Body})
			}
		}
	case "MetadataComponentDependency":
		records = append(records, o.Dependencies[values[0]]...)
	case "ApexSettings":
		records = append(records, sfapi.Record{"IsAggregateCodeCoverageOnlyEnabled": o.AggregateCoverageOnly})
	case "TestSuiteMembership":
		for suite, classes := range o.Suites {
			if !contains(values, suite) {
				continue
			}
			for _, class := range classes {
				records = append(records, sfapi.Record{"ApexTestSuite": map[string]any{"TestSuiteName": suite}, "ApexClass": map[string]any{"Name": class}})
			}
		}
		sort.SliceStable(records, func(i, j int) bool {
			left, right := records[i]["ApexClass"].(map[string]any)["Name"].(string), records[j]["ApexClass"].(map[string]any)["Name"].(string)
			if left != right {
				return left < right
			}
			return records[i]["ApexTestSuite"].(map[string]any)["TestSuiteName"].(string) < records[j]["ApexTestSuite"].(map[string]any)["TestSuiteName"].(string)
		})
	case "ApexTestSuite":
		for _, name := range values {
			if _, ok := o.Suites[name]; ok {
				records = append(records, sfapi.Record{"TestSuiteName": name})
			}
		}
	case "ApexTestRunResult":
		if run := o.runs[values[0]]; run != nil {
			status := "Completed"
			if run.pending > 0 {
				status = "Processing"
				run.pending--
			}
			records = append(records, sfapi.Record{"AsyncApexJobId": run.id, "Status": status, "TestTime": 1.0, "UserId": "005000000000001"})
		}
	case "ApexTestQueueItem":
		if run := o.runs[values[0]]; run != nil {
			records = append(records, run.queue...)
		}
	case "ApexTestResult":
		for _, run := range o.runs {
			for _, result := range run.results {
				if contains(values, result["QueueItemId"].(string)) {
					records = append(records, result)
				}
			}
		}
		sort.SliceStable(records, func(i, j int) bool { return records[i]["Id"].(string) < records[j]["Id"].(string) })
	case "ApexCodeCoverage":
		for _, record := range o.coverage {
			if contains(values, record["ApexTestClassId"].(string)) {
				records = append(records, record)
			}
		}
	case "ApexCodeCoverageAggregate":
		for _, class := range o.Classes {
			lines, ok := o.aggregate[class.ID]
			if !ok || (where != "" && !contains(values, class.ID)) {
				continue
			}
			records = append(records, sfapi.Record{
				"ApexClassOrTrigger": map[string]any{"Id": class.ID, "Name": class.Name},
				"NumLinesCovered":    float64(len(lines)),
				"NumLinesUncovered":  0.0,
				"Coverage":           map[string]any{"coveredLines": sortedLines(lines), "uncoveredLines": []any{}},
			})
		}
	default:
		return nil, &sfapi.APIError{Status: 400, ErrorCode: "INVALID_TYPE", Message: "sObject type '" + match[1] + "' is not supported."}
	}
	return records, nil
}

func sortedLines(lines map[int]bool) []any {
	numbers := make([]int, 0, len(lines))
	for line := range lines {
		numbers = append(numbers, line)
	}
	sort.Ints(numbers)
	values := make([]any, len(numbers))
	for index, line := range numbers {
		values[index] = float64(line)
	}
	return values
}

func (c *Conn) ToolingCreate(sobject string, fields sfapi.Record) (string, error) {
	o := c.org
	o.mutex.Lock()
	defer o.mutex.Unlock()
	if err := o.begin("create " + sobject); err != nil {
		return "", err
	}
	switch sobject {
	case "MetadataContainer":
		id := o.nextID("1dc")
		if o.containers == nil {
			o.containers = map[string]bool{}
		}
		o.containers[id] = true
		return id, nil
	case "ApexClassMember":
		id := o.nextID("400")
		if o.members == nil {
			o.members = map[string]sfapi.Record{}
		}
		o.members[fields["MetadataContainerId"].(string)] = fields
		return id, nil
	case "ContainerAsyncRequest":
		for _, field := range []string{"IsCheckOnly", "IsRunTests"} {
			if _, isBool := fields[field].(bool); !isBool {
				return "", &sfapi.APIError{Status: 400, ErrorCode: "JSON_PARSER_ERROR", Message: field + " must be a boolean"}
			}
		}
		id := o.nextID("1dr")
		record := sfapi.Record{"Id": id, "State": "Completed", "ErrorMsg": nil, "DeployDetails": map[string]any{"allComponentMessages": []any{}}}
		member := o.members[fields["MetadataContainerId"].(string)]
		class := o.classByID(member["ContentEntityId"].(string))
		body := member["Body"].(string)
		o.Deployed = append(o.Deployed, body)
		problem, failed := "", false
		if o.CompileProblem != nil {
			problem, failed = o.CompileProblem(class, body)
		}
		switch {
		case failed:
			record["State"] = "Failed"
			record["DeployDetails"] = map[string]any{"allComponentMessages": []any{
				map[string]any{"fileName": class.Name, "lineNumber": 1.0, "columnNumber": 1.0, "problem": problem},
			}}
		default:
			class.Body = body
			if o.FinalState != "" {
				record["State"] = o.FinalState
			}
		}
		if o.requests == nil {
			o.requests = map[string]*deployRequest{}
		}
		o.requests[id] = &deployRequest{record: record, pending: append([]string{}, o.RequestStates...)}
		return id, nil
	}
	return "", &sfapi.APIError{Status: 404, ErrorCode: "NOT_FOUND", Message: "unexpected sObject: " + sobject}
}

func (c *Conn) ToolingRetrieve(sobject, id string) (sfapi.Record, error) {
	o := c.org
	o.mutex.Lock()
	defer o.mutex.Unlock()
	if err := o.begin("retrieve " + sobject); err != nil {
		return nil, err
	}
	request := o.requests[id]
	if sobject != "ContainerAsyncRequest" || request == nil {
		return nil, &sfapi.APIError{Status: 404, ErrorCode: "NOT_FOUND", Message: "The requested resource does not exist"}
	}
	if len(request.pending) > 0 {
		state := request.pending[0]
		request.pending = request.pending[1:]
		return sfapi.Record{"Id": id, "State": state}, nil
	}
	return request.record, nil
}

func (c *Conn) ToolingDelete(sobject, id string) error {
	o := c.org
	o.mutex.Lock()
	defer o.mutex.Unlock()
	if err := o.begin("delete " + sobject); err != nil {
		return err
	}
	delete(o.containers, id)
	return nil
}

// Containers returns the number of MetadataContainers that exist.
func (o *Org) Containers() int {
	o.mutex.Lock()
	defer o.mutex.Unlock()
	return len(o.containers)
}

// outcomes runs the callback and records coverage.  The caller holds the
// mutex.
func (o *Org) outcomes(request sfapi.TestRequest) []TestOutcome {
	o.TestRequests = append(o.TestRequests, request)
	var outcomes []TestOutcome
	if o.RunTests != nil {
		outcomes = o.RunTests(o, request)
	}
	if request.SkipCodeCoverage {
		return outcomes
	}
	if o.aggregate == nil {
		o.aggregate = map[string]map[int]bool{}
	}
	for _, outcome := range outcomes {
		testClass := o.localClass(outcome.ClassName)
		for name, lines := range outcome.Coverage {
			target := o.localClass(name)
			if testClass == nil || target == nil {
				continue
			}
			if o.aggregate[target.ID] == nil {
				o.aggregate[target.ID] = map[int]bool{}
			}
			values := make([]any, len(lines))
			for index, line := range lines {
				values[index] = float64(line)
				o.aggregate[target.ID][line] = true
			}
			if o.AggregateCoverageOnly {
				continue
			}
			o.coverage = append(o.coverage, sfapi.Record{
				"ApexTestClassId":    testClass.ID,
				"ApexClassOrTrigger": map[string]any{"Id": target.ID, "Name": target.Name},
				"TestMethodName":     outcome.MethodName,
				"NumLinesCovered":    float64(len(lines)),
				"NumLinesUncovered":  0.0,
				"Coverage":           map[string]any{"coveredLines": values, "uncoveredLines": []any{}},
			})
		}
	}
	return outcomes
}

func (o *Org) classID(name string) string {
	if class := o.localClass(name); class != nil {
		return class.ID
	}
	return "01p000000000000"
}

func (c *Conn) RunTestsSynchronous(request sfapi.TestRequest) (*sfapi.SyncTestResult, error) {
	o := c.org
	o.mutex.Lock()
	defer o.mutex.Unlock()
	if err := o.begin("runTestsSynchronous"); err != nil {
		return nil, err
	}
	if o.SyncError != nil {
		return nil, o.SyncError
	}
	if len(request.Tests) != 1 {
		return nil, &sfapi.APIError{Status: 400, ErrorCode: "INVALID_INPUT", Message: "This API can only run tests from a single class"}
	}
	o.SyncRuns++
	result := &sfapi.SyncTestResult{Successes: []sfapi.SyncTestMethod{}, Failures: []sfapi.SyncTestMethod{}}
	className := request.Tests[0].ClassName
	if o.SyncCompileFailure != nil {
		if message, failed := o.SyncCompileFailure(className); failed {
			o.TestRequests = append(o.TestRequests, request)
			unknownTime := -1.0
			result.NumFailures = 1
			result.Failures = append(result.Failures, sfapi.SyncTestMethod{ID: o.classID(className), Name: className, Message: &message, Time: &unknownTime})
			return result, nil
		}
	}
	for _, outcome := range o.outcomes(request) {
		// The synchronous resource does not report test setup methods.
		if outcome.IsTestSetup {
			continue
		}
		methodName, message, time := outcome.MethodName, outcome.Message, 1.0
		method := sfapi.SyncTestMethod{ID: o.classID(outcome.ClassName), Name: outcome.ClassName, MethodName: &methodName, Time: &time}
		result.NumTestsRun++
		if outcome.Outcome == "Pass" {
			result.Successes = append(result.Successes, method)
			continue
		}
		method.Message = &message
		result.NumFailures++
		result.Failures = append(result.Failures, method)
	}
	return result, nil
}

func (c *Conn) RunTestsAsynchronous(request sfapi.TestRequest) (string, error) {
	o := c.org
	o.mutex.Lock()
	defer o.mutex.Unlock()
	if err := o.begin("runTestsAsynchronous"); err != nil {
		return "", err
	}
	o.AsyncRuns++
	run := &testRun{id: o.nextID("707"), pending: o.PendingPolls}
	queueItems := map[string]string{}
	for _, outcome := range o.outcomes(request) {
		queueItemID, ok := queueItems[outcome.ClassName]
		if !ok {
			queueItemID = o.nextID("709")
			queueItems[outcome.ClassName] = queueItemID
			run.queue = append(run.queue, sfapi.Record{"Id": queueItemID, "Status": "Completed", "ApexClassId": o.classID(outcome.ClassName), "TestRunResultId": run.id, "ParentJobId": run.id})
		}
		run.results = append(run.results, sfapi.Record{
			"Id":             o.nextID("07M"),
			"QueueItemId":    queueItemID,
			"Message":        nullable(outcome.Message),
			"StackTrace":     nil,
			"RunTime":        1.0,
			"AsyncApexJobId": run.id,
			"MethodName":     outcome.MethodName,
			"Outcome":        outcome.Outcome,
			"IsTestSetup":    outcome.IsTestSetup,
			"ApexClass":      map[string]any{"Id": o.classID(outcome.ClassName), "Name": outcome.ClassName, "NamespacePrefix": nil},
		})
	}
	if o.runs == nil {
		o.runs = map[string]*testRun{}
	}
	o.runs[run.id] = run
	return run.id, nil
}
