package org

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
	"github.com/ForceCLI/apex-mutation-testing-plugin/service"
	"github.com/ForceCLI/apex-mutation-testing-plugin/sfapi"
	"github.com/ForceCLI/apex-mutation-testing-plugin/sfapi/sfapitest"
)

func newOrg() *sfapitest.Org {
	org := &sfapitest.Org{}
	org.AddClass("Target", "public class Target {}")
	org.AddClass("TargetTest", "@IsTest class TargetTest {}")
	org.AddClass("OtherTest", "@IsTest class OtherTest {}")
	return org
}

// passing answers a test run with a pass for each requested method, or for
// methods a and b of a class requested as a whole.  Method a covers lines
// 1 and 2 of Target and method b lines 2 and 3.
func passing(_ *sfapitest.Org, request sfapi.TestRequest) []sfapitest.TestOutcome {
	coverage := map[string][]int{"a": {1, 2}, "b": {2, 3}}
	var outcomes []sfapitest.TestOutcome
	for _, item := range request.Tests {
		methods := item.TestMethods
		if methods == nil {
			methods = []string{"a", "b"}
		}
		for _, method := range methods {
			outcomes = append(outcomes, sfapitest.TestOutcome{ClassName: item.ClassName, MethodName: method, Outcome: "Pass", Coverage: map[string][]int{"Target": coverage[method]}})
		}
	}
	return outcomes
}

func repository(org *sfapitest.Org) *ClassRepository {
	repository := NewClassRepository(org.Conn(), PollOptions{})
	repository.sleep = func(time.Duration) {}
	return repository
}

func runner(org *sfapitest.Org) *TestRunner {
	runner := NewTestRunner(org.Conn())
	runner.sleep = func(time.Duration) {}
	return runner
}

func queries(org *sfapitest.Org) []string {
	var found []string
	for _, call := range org.Log {
		if soql, ok := strings.CutPrefix(call, "query "); ok {
			found = append(found, soql)
		}
	}
	return found
}

func TestReadSelectsTheClassWithoutANamespace(t *testing.T) {
	org := newOrg()
	org.Classes = append(org.Classes, &sfapitest.Class{ID: "01pNS", Name: "Managed", Namespace: "ns", Body: "x"})
	source := NewSourceProvider(repository(org), org.Conn())

	class, err := source.ReadClass("Target")
	if err != nil || class.ID != org.Classes[0].ID || class.Body != "public class Target {}" {
		t.Errorf("class = %+v, err = %v", class, err)
	}
	for _, c := range []struct {
		name string
		want bool
	}{{"Target", true}, {"Managed", false}, {"Missing", false}} {
		if exists, err := source.ClassExists(c.name); err != nil || exists != c.want {
			t.Errorf("ClassExists(%q) = %v, %v", c.name, exists, err)
		}
	}
	want := []string{
		"SELECT Id, Name, Body FROM ApexClass WHERE Name = 'Target' AND NamespacePrefix = ''",
		"SELECT Id FROM ApexClass WHERE Name = 'Target' AND NamespacePrefix = ''",
	}
	if got := queries(org)[:2]; !reflect.DeepEqual(got, want) {
		t.Errorf("queries = %q", got)
	}
}

func TestReadEscapesTheName(t *testing.T) {
	org := newOrg()
	if _, err := repository(org).Read(`My'Cl\ass`, "Id"); err != nil {
		t.Fatal(err)
	}
	if got, want := queries(org)[0], `SELECT Id FROM ApexClass WHERE Name = 'My\'Cl\\ass' AND NamespacePrefix = ''`; got != want {
		t.Errorf("query = %q", got)
	}
}

func TestAssessPerimeterReportsMissingAndNamespacedClasses(t *testing.T) {
	org := newOrg()
	org.Classes = append(org.Classes,
		&sfapitest.Class{ID: "01pNS1", Name: "Managed", Namespace: "ns"},
		&sfapitest.Class{ID: "01pNS2", Name: "TargetTest", Namespace: "ns"},
	)
	source := NewSourceProvider(repository(org), org.Conn())
	skipped, err := source.AssessPerimeter([]string{"targettest", "Managed", "Missing", "OtherTest"})
	if err != nil {
		t.Fatal(err)
	}
	want := []service.SkippedTestClass{
		{ClassName: "Managed", Reason: service.ReasonNotAccessible},
		{ClassName: "Missing", Reason: service.ReasonNotFound},
	}
	if !reflect.DeepEqual(skipped, want) {
		t.Errorf("skipped = %+v", skipped)
	}
	if got, want := queries(org)[0], "SELECT Name, NamespacePrefix FROM ApexClass WHERE Name IN ('targettest', 'Managed', 'Missing', 'OtherTest')"; got != want {
		t.Errorf("query = %q", got)
	}
}

func TestReadIdentitiesQueriesTwoHundredNamesAtATime(t *testing.T) {
	org := newOrg()
	names := make([]string, 401)
	for index := range names {
		names[index] = fmt.Sprintf("Class%d", index)
	}
	identities, err := repository(org).ReadIdentities(names)
	if err != nil || len(identities) != 0 {
		t.Fatalf("identities = %v, err = %v", identities, err)
	}
	if got := len(queries(org)); got != 3 {
		t.Errorf("queries = %d, want 3", got)
	}
	if identities, err := repository(org).ReadIdentities(nil); err != nil || len(identities) != 0 || len(queries(org)) != 3 {
		t.Errorf("no names: identities = %v, err = %v, queries = %d", identities, err, len(queries(org)))
	}
}

func TestListDependenciesSeparatesClassesAndSObjects(t *testing.T) {
	org := newOrg()
	org.Dependencies = map[string][]sfapi.Record{org.Classes[0].ID: {
		{"RefMetadataComponentName": "Helper", "RefMetadataComponentType": "ApexClass"},
		{"RefMetadataComponentName": "Invoice__c", "RefMetadataComponentType": "CustomObject"},
		{"RefMetadataComponentName": "Account", "RefMetadataComponentType": "StandardEntity"},
		{"RefMetadataComponentName": "Label", "RefMetadataComponentType": "CustomLabel"},
	}}
	source := NewSourceProvider(repository(org), org.Conn())
	dependencies, err := source.ListDependencies(service.ApexClass{ID: org.Classes[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	want := service.TypeDependencies{ApexClasses: []string{"Helper"}, SObjects: []string{"Account", "Invoice__c"}}
	if !reflect.DeepEqual(dependencies, want) {
		t.Errorf("dependencies = %+v", dependencies)
	}
}

func TestTestSuiteQueries(t *testing.T) {
	org := newOrg()
	org.Suites = map[string][]string{"Fast": {"TargetTest", "OtherTest"}, "Empty": {}, "It's": {"OtherTest"}}
	source := NewSourceProvider(repository(org), org.Conn())

	members, err := source.ReadTestSuiteMembers([]string{"Fast", "It's", "Missing"})
	if err != nil {
		t.Fatal(err)
	}
	want := []service.TestSuiteMember{{SuiteName: "Fast", ClassName: "OtherTest"}, {SuiteName: "It's", ClassName: "OtherTest"}, {SuiteName: "Fast", ClassName: "TargetTest"}}
	if !reflect.DeepEqual(members, want) {
		t.Errorf("members = %+v", members)
	}
	existing, err := source.ReadExistingTestSuiteNames([]string{"Empty", "Missing"})
	if err != nil || !reflect.DeepEqual(existing, []string{"Empty"}) {
		t.Errorf("existing = %v, err = %v", existing, err)
	}
	wantQueries := []string{
		`SELECT ApexTestSuite.TestSuiteName, ApexClass.Name FROM TestSuiteMembership WHERE ApexTestSuite.TestSuiteName IN ('Fast', 'It\'s', 'Missing') ORDER BY ApexClass.Name`,
		`SELECT TestSuiteName FROM ApexTestSuite WHERE TestSuiteName IN ('Empty', 'Missing')`,
	}
	if got := queries(org); !reflect.DeepEqual(got, wantQueries) {
		t.Errorf("queries = %q", got)
	}
}

func TestSchemaProviderMapsDescribeFieldTypes(t *testing.T) {
	org := newOrg()
	org.Describes = map[string][]sfapi.Field{"Account": {
		{Name: "NumberOfEmployees", Type: "int"}, {Name: "AnnualRevenue", Type: "currency"}, {Name: "Rate__c", Type: "percent"},
		{Name: "Score__c", Type: "double"}, {Name: "OwnerId", Type: "reference"}, {Name: "Id", Type: "id"},
		{Name: "Name", Type: "string"}, {Name: "Industry", Type: "picklist"}, {Name: "IsDeleted", Type: "boolean"},
		{Name: "CreatedDate", Type: "datetime"}, {Name: "Since__c", Type: "date"}, {Name: "BillingAddress", Type: "address"},
	}}
	schema := NewSchemaProvider(org.Conn())
	if err := schema.Describe([]string{"Account", "Unknown__c"}); err != nil {
		t.Fatal(err)
	}
	want := map[string]apextype.Type{
		"numberofemployees": apextype.Integer, "ANNUALREVENUE": apextype.Decimal, "Rate__c": apextype.Double, "Score__c": apextype.Double,
		"OwnerId": apextype.ID, "Id": apextype.ID, "Name": apextype.String, "Industry": apextype.String, "IsDeleted": apextype.Boolean,
		"CreatedDate": apextype.DateTime, "Since__c": apextype.Date, "BillingAddress": apextype.Object,
	}
	for field, wantType := range want {
		if got, ok := schema.FieldType("ACCOUNT", field); !ok || got != wantType {
			t.Errorf("FieldType(%q) = %v, %v; want %v", field, got, ok, wantType)
		}
	}
	if _, ok := schema.FieldType("Account", "Missing"); ok {
		t.Errorf("a field that does not exist has a type")
	}
	if _, ok := schema.FieldType("Unknown__c", "Name"); ok {
		t.Errorf("an sObject whose describe failed has a field type")
	}
}

func TestUpdateDeploysThroughAContainerAndDeletesIt(t *testing.T) {
	org := newOrg()
	org.RequestStates = []string{"Queued", "Queued"}
	repo := repository(org)
	var sleeps []time.Duration
	repo.sleep = func(d time.Duration) { sleeps = append(sleeps, d) }

	err := repo.Update(service.ApexClass{ID: org.Classes[0].ID, Body: "public class Target { /* v2 */ }"}, service.SkipTests)
	repo.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if got := org.ClassBody("Target"); got != "public class Target { /* v2 */ }" {
		t.Errorf("body = %q", got)
	}
	want := []string{"create MetadataContainer", "create ApexClassMember", "create ContainerAsyncRequest", "retrieve ContainerAsyncRequest", "retrieve ContainerAsyncRequest", "retrieve ContainerAsyncRequest", "delete MetadataContainer"}
	if !reflect.DeepEqual(org.Log, want) {
		t.Errorf("calls = %q", org.Log)
	}
	if !reflect.DeepEqual(sleeps, []time.Duration{100 * time.Millisecond, 150 * time.Millisecond}) {
		t.Errorf("sleeps = %v", sleeps)
	}
	if org.Containers() != 0 {
		t.Errorf("the container was not deleted")
	}
}

func TestPollIntervalGrowsToTheMaximum(t *testing.T) {
	org := newOrg()
	org.RequestStates = strings.Split(strings.Repeat("Queued,", 10), ",")[:10]
	repo := repository(org)
	var sleeps []time.Duration
	repo.sleep = func(d time.Duration) { sleeps = append(sleeps, d) }
	if err := repo.Update(service.ApexClass{ID: org.Classes[0].ID, Body: "x"}, service.RunTests); err != nil {
		t.Fatal(err)
	}
	repo.Wait()
	want := []time.Duration{100, 150, 225, 337, 505, 757, 1135, 1702, 2000, 2000}
	for index := range want {
		want[index] *= time.Millisecond
	}
	if !reflect.DeepEqual(sleeps, want) {
		t.Errorf("sleeps = %v", sleeps)
	}
}

func TestUpdateReportsAFailedDeployment(t *testing.T) {
	org := newOrg()
	org.CompileProblem = func(*sfapitest.Class, string) (string, bool) { return "Unexpected token '}'.", true }
	repo := repository(org)
	err := repo.Update(service.ApexClass{ID: org.Classes[0].ID, Body: "broken"}, service.RunTests)
	repo.Wait()
	var failed *DeploymentFailedError
	if !errors.As(err, &failed) {
		t.Fatalf("err = %v", err)
	}
	if got, want := err.Error(), "Deployment failed:\n[Target:1:1] Unexpected token '}'."; got != want {
		t.Errorf("message = %q", got)
	}
	if org.ClassBody("Target") != "public class Target {}" || org.Containers() != 0 {
		t.Errorf("the class changed or the container remains")
	}
}

func TestDeploymentErrorTexts(t *testing.T) {
	cases := []struct {
		name   string
		result sfapi.Record
		want   string
	}{
		{"component messages", sfapi.Record{"DeployDetails": map[string]any{"allComponentMessages": []any{
			map[string]any{"fileName": "A", "lineNumber": 3.0, "columnNumber": 7.0, "problem": "p1"},
			map[string]any{"fileName": "B", "lineNumber": nil, "problem": "p2"},
		}}}, "[A:3:7] p1\n[B:null:undefined] p2"},
		{"error message", sfapi.Record{"ErrorMsg": "The container is locked"}, "The container is locked"},
		{"nothing", sfapi.Record{"ErrorMsg": nil}, "Unknown error"},
	}
	for _, c := range cases {
		if got := deploymentErrors(c.result); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestOnlyTheFailedStateIsADeploymentError(t *testing.T) {
	for _, state := range []string{"Error", "Aborted"} {
		org := newOrg()
		org.FinalState = state
		repo := repository(org)
		if err := repo.Update(service.ApexClass{ID: org.Classes[0].ID, Body: "x"}, service.RunTests); err != nil {
			t.Errorf("state %s: err = %v", state, err)
		}
		repo.Wait()
	}
}

func TestPollTimeout(t *testing.T) {
	org := newOrg()
	org.RequestStates = []string{"Queued", "Queued", "Queued"}
	repo := repository(org)
	clock := time.Unix(0, 0)
	repo.now = func() time.Time { return clock }
	repo.sleep = func(time.Duration) { clock = clock.Add(3 * time.Minute) }
	err := repo.Update(service.ApexClass{ID: org.Classes[0].ID, Body: "x"}, service.RunTests)
	repo.Wait()
	var timeout *PollTimeoutError
	if !errors.As(err, &timeout) || timeout.LastState != "Queued" {
		t.Fatalf("err = %v", err)
	}
	if !strings.HasSuffix(err.Error(), "did not reach a terminal state within the poll timeout (last state: Queued)") {
		t.Errorf("message = %q", err.Error())
	}
}

func TestUpdateFailsWhenTheOrgReturnsNoID(t *testing.T) {
	org := newOrg()
	conn := &noIDConn{Conn: org.Conn(), sobject: "MetadataContainer"}
	repo := NewClassRepository(conn, PollOptions{})
	if err := repo.Update(service.ApexClass{ID: "x"}, service.RunTests); err == nil || err.Error() != "MetadataContainer did not return an ID" {
		t.Errorf("err = %v", err)
	}
	conn.sobject = "ContainerAsyncRequest"
	err := repo.Update(service.ApexClass{ID: org.Classes[0].ID}, service.RunTests)
	repo.Wait()
	if err == nil || err.Error() != "ContainerAsyncRequest did not return an ID" {
		t.Errorf("err = %v", err)
	}
}

// noIDConn answers the creation of one sObject without an id.
type noIDConn struct {
	sfapi.Conn
	sobject string
}

func (c *noIDConn) ToolingCreate(sobject string, fields sfapi.Record) (string, error) {
	if sobject == c.sobject {
		return "", nil
	}
	return c.Conn.ToolingCreate(sobject, fields)
}

func ids(tests *service.LineTests, line int) []string {
	return tests.Get(line).IDs()
}

func TestBaselineOfOneClassRunsSynchronouslyWithCoverage(t *testing.T) {
	org := newOrg()
	org.RunTests = passing
	baseline, err := runner(org).TestMethodsPerLines([]string{"TargetTest"}, service.NewPerTestCoverageStrategy("target"))
	if err != nil {
		t.Fatal(err)
	}
	if org.SyncRuns != 1 || org.AsyncRuns != 0 {
		t.Errorf("sync runs = %d, async runs = %d", org.SyncRuns, org.AsyncRuns)
	}
	if request := org.TestRequests[0]; request.SkipCodeCoverage || request.TestLevel != "" || request.MaxFailedTests != 0 || !reflect.DeepEqual(request.Tests, []sfapi.TestItem{{ClassName: "TargetTest"}}) {
		t.Errorf("request = %+v", request)
	}
	if baseline.Outcome != "Passed" || baseline.TestsRan != 2 || baseline.OtherFailureCount != 0 || len(baseline.CompileFailures) != 0 {
		t.Errorf("baseline = %+v", baseline)
	}
	if !reflect.DeepEqual(baseline.TestMethodsPerLine.Lines(), []int{1, 2, 3}) {
		t.Errorf("lines = %v", baseline.TestMethodsPerLine.Lines())
	}
	if got := ids(baseline.TestMethodsPerLine, 2); !reflect.DeepEqual(got, []string{"TargetTest.a", "TargetTest.b"}) {
		t.Errorf("line 2 = %v", got)
	}
	testClassID := org.Classes[1].ID
	want := []string{
		"SELECT ApexTestClassId, ApexClassOrTrigger.Id, ApexClassOrTrigger.Name, TestMethodName, NumLinesCovered, NumLinesUncovered, Coverage FROM ApexCodeCoverage WHERE ApexTestClassId IN ('" + testClassID + "')",
		"SELECT ApexClassOrTrigger.Id, ApexClassOrTrigger.Name, NumLinesCovered, NumLinesUncovered, Coverage FROM ApexCodeCoverageAggregate WHERE ApexClassorTriggerId IN ('" + org.Classes[0].ID + "')",
	}
	if got := queries(org); !reflect.DeepEqual(got, want) {
		t.Errorf("queries = %q", got)
	}
}

func TestBaselineOfSeveralClassesRunsAsynchronously(t *testing.T) {
	org := newOrg()
	org.PendingPolls = 1
	org.RunTests = func(o *sfapitest.Org, request sfapi.TestRequest) []sfapitest.TestOutcome {
		outcomes := passing(o, request)
		return append([]sfapitest.TestOutcome{{ClassName: "TargetTest", MethodName: "setup", Outcome: "Pass", IsTestSetup: true}}, outcomes...)
	}
	baseline, err := runner(org).TestMethodsPerLines([]string{"TargetTest", "OtherTest"}, service.NewPerTestCoverageStrategy("Target"))
	if err != nil {
		t.Fatal(err)
	}
	if org.SyncRuns != 0 || org.AsyncRuns != 1 {
		t.Errorf("sync runs = %d, async runs = %d", org.SyncRuns, org.AsyncRuns)
	}
	if request := org.TestRequests[0]; request.TestLevel != "RunSpecifiedTests" || request.SkipCodeCoverage {
		t.Errorf("request = %+v", request)
	}
	// The test setup method is not counted.
	if baseline.Outcome != "Passed" || baseline.TestsRan != 4 {
		t.Errorf("baseline = %+v", baseline)
	}
	if got := ids(baseline.TestMethodsPerLine, 2); !reflect.DeepEqual(got, []string{"TargetTest.a", "TargetTest.b", "OtherTest.a", "OtherTest.b"}) {
		t.Errorf("line 2 = %v", got)
	}
	found := queries(org)
	if !strings.HasPrefix(found[0], "SELECT AsyncApexJobId, Status, ClassesCompleted, ClassesEnqueued, MethodsEnqueued, StartTime, EndTime, TestTime, TestSetupTime, UserId FROM ApexTestRunResult WHERE AsyncApexJobId = '707") {
		t.Errorf("summary query = %q", found[0])
	}
	if !strings.HasPrefix(found[1], "SELECT Id, Status, ApexClassId, TestRunResultId, ParentJobId FROM ApexTestQueueItem WHERE ParentJobId = '707") {
		t.Errorf("queue query = %q", found[1])
	}
	// The first poll finds the run in progress, the second finds it done.
	if !strings.Contains(found[4], "IsTestSetup, ApexClass.Id, ApexClass.Name, ApexClass.NamespacePrefix FROM ApexTestResult WHERE QueueItemId IN ('709") {
		t.Errorf("result query = %q", found[4])
	}
}

func TestOrgBeforeVersion61HasNoTestSetupFields(t *testing.T) {
	org := newOrg()
	org.MaxVersion = "60.0"
	org.RunTests = passing
	if _, err := runner(org).RunTestMethods(service.NewTestSet("TargetTest.a", "OtherTest.a")); err != nil {
		t.Fatal(err)
	}
	for _, soql := range queries(org) {
		if strings.Contains(soql, "TestSetup") {
			t.Errorf("query names a test setup field: %q", soql)
		}
	}
}

func TestAggregateStrategyUsesClassCoverage(t *testing.T) {
	org := newOrg()
	org.AggregateCoverageOnly = true
	org.RunTests = passing
	baseline, err := runner(org).TestMethodsPerLines([]string{"TargetTest"}, service.NewAggregateCoverageStrategy("Target"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []int{1, 2, 3} {
		if got := ids(baseline.TestMethodsPerLine, line); !reflect.DeepEqual(got, []string{"TargetTest.a", "TargetTest.b"}) {
			t.Errorf("line %d = %v", line, got)
		}
	}
	// No test recorded coverage, so the aggregate of every class is read.
	if got, want := queries(org)[1], "SELECT ApexClassOrTrigger.Id, ApexClassOrTrigger.Name, NumLinesCovered, NumLinesUncovered, Coverage FROM ApexCodeCoverageAggregate"; got != want {
		t.Errorf("aggregate query = %q", got)
	}
}

func TestRunTestMethodsGroupsMethodsByClassWithoutCoverage(t *testing.T) {
	org := newOrg()
	org.RunTests = func(o *sfapitest.Org, request sfapi.TestRequest) []sfapitest.TestOutcome {
		outcomes := passing(o, request)
		outcomes[1].Outcome = "Fail"
		outcomes[1].Message = "Assertion Failed"
		return outcomes
	}
	result, err := runner(org).RunTestMethods(service.NewTestSet("TargetTest.a", "TargetTest.b"))
	if err != nil {
		t.Fatal(err)
	}
	if request := org.TestRequests[0]; !request.SkipCodeCoverage || !reflect.DeepEqual(request.Tests, []sfapi.TestItem{{ClassName: "TargetTest", TestMethods: []string{"a", "b"}}}) {
		t.Errorf("request = %+v", request)
	}
	want := &service.TestRunResult{Outcome: "Failed", Tests: []service.TestMethodResult{
		{ClassName: "TargetTest", MethodName: "a", Outcome: "Pass"},
		{ClassName: "TargetTest", MethodName: "b", Outcome: "Fail"},
	}}
	if !reflect.DeepEqual(result, want) {
		t.Errorf("result = %+v", result)
	}
	if len(queries(org)) != 0 {
		t.Errorf("a run without coverage made queries: %q", queries(org))
	}
}

func TestAsynchronousOutcome(t *testing.T) {
	cases := []struct {
		name     string
		outcomes []string
		want     string
	}{
		{"all pass", []string{"Pass", "Pass"}, "Passed"},
		{"a failure", []string{"Pass", "Fail"}, "Failed"},
		{"a compile failure", []string{"CompileFail", "Pass"}, "Failed"},
		{"only skipped", []string{"Skip", "Skip"}, "Skipped"},
	}
	for _, c := range cases {
		org := newOrg()
		org.RunTests = func(*sfapitest.Org, sfapi.TestRequest) []sfapitest.TestOutcome {
			return []sfapitest.TestOutcome{
				{ClassName: "TargetTest", MethodName: "a", Outcome: c.outcomes[0]},
				{ClassName: "OtherTest", MethodName: "a", Outcome: c.outcomes[1]},
			}
		}
		result, err := runner(org).RunTestMethods(service.NewTestSet("TargetTest.a", "OtherTest.a"))
		if err != nil || result.Outcome != c.want {
			t.Errorf("%s: outcome = %v, err = %v", c.name, result, err)
		}
	}
}

func TestSynchronousFailureFallsBackToAsynchronous(t *testing.T) {
	transient := &sfapi.APIError{Status: 503, ErrorCode: "SERVER_UNAVAILABLE", Message: "try later"}
	permanent := &sfapi.APIError{Status: 403, ErrorCode: "INSUFFICIENT_ACCESS", Message: "no View Setup"}
	cases := []struct {
		name         string
		err          error
		wantAttempts int
	}{
		{"an error that may not repeat keeps the synchronous resource in use", transient, 3},
		{"a permission error stops the use of the synchronous resource", permanent, 1},
		{"an error without a code keeps the synchronous resource in use", errors.New("connection reset"), 3},
	}
	for _, c := range cases {
		org := newOrg()
		org.RunTests = passing
		org.SyncError = c.err
		r := runner(org)
		var reported []error
		r.OnSyncFallback = func(err error) { reported = append(reported, err) }
		for range 3 {
			result, err := r.RunTestMethods(service.NewTestSet("TargetTest.a"))
			if err != nil || result.Outcome != "Passed" {
				t.Fatalf("%s: result = %+v, err = %v", c.name, result, err)
			}
		}
		attempts := 0
		for _, call := range org.Log {
			if call == "runTestsSynchronous" {
				attempts++
			}
		}
		if attempts != c.wantAttempts || org.AsyncRuns != 3 {
			t.Errorf("%s: synchronous attempts = %d, asynchronous runs = %d", c.name, attempts, org.AsyncRuns)
		}
		if len(reported) != 1 || reported[0] != c.err {
			t.Errorf("%s: reported = %v", c.name, reported)
		}
	}
}

func TestFallbackErrorIsReturned(t *testing.T) {
	org := newOrg()
	org.SyncError = errors.New("sync failed")
	org.Fail = func(call string) error {
		if call == "runTestsAsynchronous" {
			return errors.New("async failed")
		}
		return nil
	}
	r := runner(org)
	reported := 0
	r.OnSyncFallback = func(error) { reported++ }
	if _, err := r.RunTestMethods(service.NewTestSet("TargetTest.a")); err == nil || err.Error() != "async failed" {
		t.Errorf("err = %v", err)
	}
	if reported != 1 {
		t.Errorf("reported = %d", reported)
	}
}

func TestSynchronousCompileFailureIsACompileFailRow(t *testing.T) {
	org := newOrg()
	org.SyncCompileFailure = func(string) (string, bool) { return "line 3, column 5: Variable does not exist: x", true }
	baseline, err := runner(org).TestMethodsPerLines([]string{"TargetTest"}, service.NewPerTestCoverageStrategy("Target"))
	if err != nil {
		t.Fatal(err)
	}
	want := []service.BaselineCompileFailure{{ClassName: "TargetTest", Message: "line 3, column 5: Variable does not exist: x"}}
	if !reflect.DeepEqual(baseline.CompileFailures, want) || baseline.OtherFailureCount != 0 || baseline.TestsRan != 1 || baseline.Outcome != "Failed" {
		t.Errorf("baseline = %+v", baseline)
	}
}

func TestNormalizeSyncCompileFailureRequiresEveryMarker(t *testing.T) {
	matching := func() *testResult {
		return &testResult{outcome: "Failed", testsRan: 0, failing: 1, tests: []testRow{{className: "T", methodName: "null", methodMissing: true, outcome: outcomeFail, runTime: -1}}}
	}
	result := matching()
	normalizeSyncCompileFailure(result)
	if row := result.tests[0]; row.outcome != outcomeCompileFail || row.methodName != compileMethodName || result.failing != 0 {
		t.Errorf("a matching result was not rewritten: %+v", result)
	}
	changes := map[string]func(*testResult){
		"two rows":       func(r *testResult) { r.tests = append(r.tests, r.tests[0]) },
		"a method name":  func(r *testResult) { r.tests[0].methodMissing = false },
		"a run time":     func(r *testResult) { r.tests[0].runTime = 0 },
		"a test ran":     func(r *testResult) { r.testsRan = 1 },
		"two failures":   func(r *testResult) { r.failing = 2 },
		"no rows at all": func(r *testResult) { r.tests = nil },
	}
	for name, change := range changes {
		result := matching()
		change(result)
		normalizeSyncCompileFailure(result)
		for _, row := range result.tests {
			if row.outcome != outcomeFail {
				t.Errorf("%s: the result was rewritten", name)
			}
		}
	}
}

func TestPartitionOutcomes(t *testing.T) {
	tests := []testRow{
		{className: "A", methodName: "setup", outcome: outcomePass},
		{className: "A", methodName: "ok", outcome: outcomePass},
		{className: "A", methodName: "bad", outcome: outcomeFail},
		{className: "B", methodName: compileMethodName, outcome: outcomeCompileFail, message: "first"},
		{className: "b", methodName: compileMethodName, outcome: outcomeCompileFail, message: "second"},
		{className: "C", methodName: "skipped", outcome: outcomeSkip},
	}
	setup := []testRow{{className: "a", methodName: "SETUP"}}
	compileFailures, otherFailureCount, executed, testsRan := partitionOutcomes(tests, setup)
	if !reflect.DeepEqual(compileFailures, []service.BaselineCompileFailure{{ClassName: "B", Message: "first"}}) {
		t.Errorf("compileFailures = %+v", compileFailures)
	}
	if otherFailureCount != 2 || testsRan != 5 || len(executed) != 3 {
		t.Errorf("otherFailureCount = %d, testsRan = %d, executed = %d", otherFailureCount, testsRan, len(executed))
	}
}

func TestAsynchronousRunErrors(t *testing.T) {
	org := newOrg()
	org.RunTests = func(*sfapitest.Org, sfapi.TestRequest) []sfapitest.TestOutcome { return nil }
	_, err := runner(org).RunTestMethods(service.NewTestSet("TargetTest.a", "OtherTest.a"))
	if err == nil || !strings.HasPrefix(err.Error(), "No test queue items found for test run ID: 707") {
		t.Errorf("err = %v", err)
	}

	org = newOrg()
	org.Fail = func(call string) error {
		if call == "versions" {
			return errors.New("offline")
		}
		return nil
	}
	if _, err := runner(org).RunTestMethods(service.NewTestSet("TargetTest.a", "OtherTest.a")); err == nil || err.Error() != "Error retrieving max api version" {
		t.Errorf("err = %v", err)
	}
}

func TestRunTestMethodsWithoutATestSet(t *testing.T) {
	if _, err := runner(newOrg()).RunTestMethods(nil); err == nil || err.Error() != "ids is not iterable" {
		t.Errorf("err = %v", err)
	}
}

func hooks(calls *[]string) service.PrepareHooks {
	return service.PrepareHooks{
		OnVerifying:        func() { *calls = append(*calls, "verifying") },
		OnVerified:         func() { *calls = append(*calls, "verified") },
		OnBaselineStarting: func() { *calls = append(*calls, "baseline") },
	}
}

func testBed(org *sfapitest.Org) *TestBed {
	return NewTestBed(repository(org), runner(org), org.Conn(), "Target")
}

func TestPrepareDeploysTheOriginalAndRunsTheBaseline(t *testing.T) {
	org := newOrg()
	org.RunTests = passing
	bed := testBed(org)
	clock := time.Unix(0, 0)
	bed.now = func() time.Time { clock = clock.Add(250 * time.Millisecond); return clock }
	var calls []string
	baseline, err := bed.Prepare(service.ApexClass{ID: org.Classes[0].ID, Body: "public class Target {}"}, []string{"TargetTest"}, hooks(&calls))
	bed.repository.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"verifying", "verified", "baseline"}) {
		t.Errorf("hooks = %v", calls)
	}
	if baseline.Fidelity != service.FidelityPerTest || baseline.ApplyMs != 250 || baseline.RunMs != 250 || baseline.TestsRan != 2 {
		t.Errorf("baseline = %+v", baseline)
	}
	if !reflect.DeepEqual(org.Deployed, []string{"public class Target {}"}) {
		t.Errorf("deployed = %q", org.Deployed)
	}
}

func TestPrepareUsesAggregateCoverageWhenTheOrgStoresOnlyThat(t *testing.T) {
	org := newOrg()
	org.AggregateCoverageOnly = true
	org.RunTests = passing
	bed := testBed(org)
	var calls []string
	baseline, err := bed.Prepare(service.ApexClass{ID: org.Classes[0].ID, Body: "x"}, []string{"TargetTest"}, hooks(&calls))
	bed.repository.Wait()
	if err != nil || baseline.Fidelity != service.FidelityAggregate || len(baseline.TestMethodsPerLine.Lines()) != 3 {
		t.Errorf("baseline = %+v, err = %v", baseline, err)
	}
}

func TestPrepareReportsAClassThatDoesNotCompile(t *testing.T) {
	org := newOrg()
	org.CompileProblem = func(*sfapitest.Class, string) (string, bool) { return "Invalid type: Missing", true }
	bed := testBed(org)
	var calls []string
	_, err := bed.Prepare(service.ApexClass{ID: org.Classes[0].ID, Body: "x"}, []string{"TargetTest"}, hooks(&calls))
	bed.repository.Wait()
	var compilation *service.CompilationCheckFailedError
	if !errors.As(err, &compilation) || compilation.Reason.Error() != "Deployment failed:\n[Target:1:1] Invalid type: Missing" {
		t.Fatalf("err = %v", err)
	}
	if !reflect.DeepEqual(calls, []string{"verifying"}) {
		t.Errorf("hooks = %v", calls)
	}
}

func TestEvaluateAndRestore(t *testing.T) {
	org := newOrg()
	org.RunTests = passing
	bed := testBed(org)
	if _, err := bed.Evaluate("x", service.NewTestSet("TargetTest.a")); err == nil || err.Error() != "OrgMutationTestBed: prepare() must run before evaluate() or restore()" {
		t.Errorf("evaluate before prepare: err = %v", err)
	}
	if err := bed.Restore(service.SkipTests); err == nil {
		t.Errorf("restore before prepare returned no error")
	}
	var calls []string
	original := service.ApexClass{ID: org.Classes[0].ID, Body: "public class Target {}"}
	if _, err := bed.Prepare(original, []string{"TargetTest"}, hooks(&calls)); err != nil {
		t.Fatal(err)
	}

	verdict, err := bed.Evaluate("public class Target { /* mutant */ }", service.NewTestSet("TargetTest.b"))
	if err != nil || verdict.NotCompilable || verdict.Result.Outcome != "Passed" || len(verdict.Result.Tests) != 1 {
		t.Errorf("verdict = %+v, err = %v", verdict, err)
	}
	if org.ClassBody("Target") != "public class Target { /* mutant */ }" {
		t.Errorf("the mutant was not deployed")
	}

	// A deployment deletes its container in the background, which reads
	// the fields of the fake org: wait for it before changing them.
	bed.repository.Wait()
	org.CompileProblem = func(_ *sfapitest.Class, body string) (string, bool) { return "Missing ';'", body == "broken" }
	verdict, err = bed.Evaluate("broken", service.NewTestSet("TargetTest.b"))
	if err != nil || !verdict.NotCompilable || verdict.Detail != "Deployment failed:\n[Target:1:1] Missing ';'" || verdict.Result != nil {
		t.Errorf("verdict = %+v, err = %v", verdict, err)
	}

	bed.repository.Wait()
	org.Fail = func(call string) error {
		if call == "create ApexClassMember" {
			return errors.New("UNABLE_TO_LOCK_ROW")
		}
		return nil
	}
	if _, err := bed.Evaluate("y", service.NewTestSet("TargetTest.b")); err == nil || err.Error() != "UNABLE_TO_LOCK_ROW" {
		t.Errorf("err = %v", err)
	}
	bed.repository.Wait()
	org.Fail = nil

	if err := bed.Restore(service.SkipTests); err != nil {
		t.Fatal(err)
	}
	bed.repository.Wait()
	if org.ClassBody("Target") != original.Body {
		t.Errorf("the original was not restored")
	}
}

func TestNewEngine(t *testing.T) {
	org := newOrg()
	org.RunTests = passing
	engine := NewEngine(org.Conn(), "Target", nil)
	if exists, err := engine.Source.ClassExists("Target"); err != nil || !exists {
		t.Errorf("exists = %v, err = %v", exists, err)
	}
	if engine.Schema == nil || engine.TestBed == nil {
		t.Errorf("engine = %+v", engine)
	}
	engine.Close()
}
