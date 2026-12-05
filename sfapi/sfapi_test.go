package sfapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

type recordedRequest struct {
	method string
	path   string
	query  string
	body   string
	auth   string
}

// serve starts a server that records each request and answers with the
// handler's status and body.
func serve(t *testing.T, handler func(request recordedRequest) (int, string)) (*Client, *[]recordedRequest) {
	t.Helper()
	var requests []recordedRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		request := recordedRequest{method: r.Method, path: r.URL.Path, query: r.URL.Query().Get("q"), body: string(body), auth: r.Header.Get("Authorization")}
		requests = append(requests, request)
		status, response := handler(request)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		io.WriteString(w, response)
	}))
	t.Cleanup(server.Close)
	return NewClient(server.URL+"/", "token", "v64.0"), &requests
}

func TestToolingQueryReadsEveryPage(t *testing.T) {
	client, requests := serve(t, func(request recordedRequest) (int, string) {
		if strings.HasSuffix(request.path, "/tooling/query") {
			return 200, `{"totalSize":3,"done":false,"nextRecordsUrl":"/services/data/v64.0/tooling/query/01g-2000","records":[{"Name":"A"},{"Name":"B"}]}`
		}
		return 200, `{"totalSize":3,"done":true,"records":[{"Name":"C"}]}`
	})
	records, err := client.ToolingQuery("SELECT Name FROM ApexClass WHERE Name = 'A'")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, record := range records {
		names = append(names, record["Name"].(string))
	}
	if !reflect.DeepEqual(names, []string{"A", "B", "C"}) {
		t.Errorf("names = %v", names)
	}
	first := (*requests)[0]
	if first.method != "GET" || first.path != "/services/data/v64.0/tooling/query" || first.query != "SELECT Name FROM ApexClass WHERE Name = 'A'" || first.auth != "Bearer token" {
		t.Errorf("first request = %+v", first)
	}
	if second := (*requests)[1]; second.path != "/services/data/v64.0/tooling/query/01g-2000" {
		t.Errorf("second request = %+v", second)
	}
}

func TestToolingCreateSendsTypedJSONAndReturnsTheID(t *testing.T) {
	client, requests := serve(t, func(recordedRequest) (int, string) {
		return 201, `{"id":"1dr000000000001","success":true,"errors":[]}`
	})
	id, err := client.ToolingCreate("ContainerAsyncRequest", Record{"IsCheckOnly": false, "MetadataContainerId": "1dc1", "IsRunTests": true})
	if err != nil || id != "1dr000000000001" {
		t.Fatalf("id = %q, err = %v", id, err)
	}
	request := (*requests)[0]
	if request.method != "POST" || request.path != "/services/data/v64.0/tooling/sobjects/ContainerAsyncRequest" {
		t.Errorf("request = %+v", request)
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(request.body), &sent); err != nil {
		t.Fatal(err)
	}
	if sent["IsCheckOnly"] != false || sent["IsRunTests"] != true || sent["MetadataContainerId"] != "1dc1" {
		t.Errorf("body = %s", request.body)
	}
}

func TestRetrieveAndDelete(t *testing.T) {
	client, requests := serve(t, func(request recordedRequest) (int, string) {
		if request.method == "DELETE" {
			return 204, ""
		}
		return 200, `{"Id":"1dr1","State":"Completed"}`
	})
	record, err := client.ToolingRetrieve("ContainerAsyncRequest", "1dr1")
	if err != nil || record["State"] != "Completed" {
		t.Fatalf("record = %v, err = %v", record, err)
	}
	if err := client.ToolingDelete("MetadataContainer", "1dc1"); err != nil {
		t.Fatal(err)
	}
	if got := (*requests)[1]; got.method != "DELETE" || got.path != "/services/data/v64.0/tooling/sobjects/MetadataContainer/1dc1" {
		t.Errorf("delete request = %+v", got)
	}
}

func TestErrorResponseBecomesAnAPIError(t *testing.T) {
	client, _ := serve(t, func(recordedRequest) (int, string) {
		return 403, `[{"message":"insufficient access rights on cross-reference id","errorCode":"INSUFFICIENT_ACCESS_OR_READONLY","fields":[]}]`
	})
	_, err := client.RunTestsSynchronous(TestRequest{Tests: []TestItem{{ClassName: "T"}}})
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v", err)
	}
	if apiErr.Status != 403 || apiErr.ErrorCode != "INSUFFICIENT_ACCESS_OR_READONLY" || err.Error() != "insufficient access rights on cross-reference id" {
		t.Errorf("apiErr = %+v", apiErr)
	}
}

func TestErrorResponseThatIsNotJSONKeepsTheStatus(t *testing.T) {
	client, _ := serve(t, func(recordedRequest) (int, string) { return 503, "Service Unavailable" })
	_, err := client.ToolingQuery("SELECT Id FROM ApexClass")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 503 || !strings.Contains(err.Error(), "Service Unavailable") {
		t.Errorf("err = %v", err)
	}
}

func TestRunTestsSynchronousSendsTheRequestWithoutATestLevel(t *testing.T) {
	client, requests := serve(t, func(recordedRequest) (int, string) {
		return 200, `{"numTestsRun":2,"numFailures":1,"totalTime":12.0,"successes":[{"id":"01p1","name":"T","methodName":"a","namespace":null,"time":3.0}],"failures":[{"id":"01p1","name":"T","methodName":null,"namespace":"ns","message":"boom","stackTrace":"Class.T.b: line 1, column 1","time":-1.0}]}`
	})
	result, err := client.RunTestsSynchronous(TestRequest{Tests: []TestItem{{ClassName: "T", TestMethods: []string{"a", "b"}}}, SkipCodeCoverage: true})
	if err != nil {
		t.Fatal(err)
	}
	request := (*requests)[0]
	if request.path != "/services/data/v64.0/tooling/runTestsSynchronous" || request.body != `{"tests":[{"className":"T","testMethods":["a","b"]}],"skipCodeCoverage":true,"maxFailedTests":0}` {
		t.Errorf("request = %+v", request)
	}
	if result.NumTestsRun != 2 || len(result.Successes) != 1 || *result.Successes[0].MethodName != "a" || result.Successes[0].Namespace != nil {
		t.Errorf("successes = %+v", result)
	}
	failure := result.Failures[0]
	if failure.MethodName != nil || *failure.Namespace != "ns" || *failure.Message != "boom" || *failure.Time != -1 {
		t.Errorf("failure = %+v", failure)
	}
}

func TestRunTestsAsynchronousReturnsTheRunID(t *testing.T) {
	client, requests := serve(t, func(recordedRequest) (int, string) { return 200, `"707000000000001"` })
	id, err := client.RunTestsAsynchronous(TestRequest{Tests: []TestItem{{ClassName: "A"}, {ClassName: "B"}}, TestLevel: "RunSpecifiedTests"})
	if err != nil || id != "707000000000001" {
		t.Fatalf("id = %q, err = %v", id, err)
	}
	if request := (*requests)[0]; request.path != "/services/data/v64.0/tooling/runTestsAsynchronous" || request.body != `{"tests":[{"className":"A"},{"className":"B"}],"testLevel":"RunSpecifiedTests","skipCodeCoverage":false,"maxFailedTests":0}` {
		t.Errorf("request = %+v", request)
	}
}

func TestDescribeAndMaxAPIVersion(t *testing.T) {
	client, requests := serve(t, func(request recordedRequest) (int, string) {
		if request.path == "/services/data" {
			return 200, `[{"version":"9.0"},{"version":"67.0"},{"version":"60.0"}]`
		}
		return 200, `{"name":"Account","fields":[{"name":"Name","type":"string"},{"name":"AnnualRevenue","type":"currency"}]}`
	})
	version, err := client.MaxAPIVersion()
	if err != nil || version != "67.0" {
		t.Errorf("version = %q, err = %v", version, err)
	}
	other := client.WithAPIVersion("67.0")
	result, err := other.Describe("Account")
	if err != nil || len(result.Fields) != 2 || result.Fields[1].Type != "currency" {
		t.Errorf("describe = %+v, err = %v", result, err)
	}
	if got := (*requests)[1].path; got != "/services/data/v67.0/sobjects/Account/describe" {
		t.Errorf("describe path = %q", got)
	}
	if client.APIVersion() != "64.0" || other.APIVersion() != "67.0" {
		t.Errorf("versions = %q, %q", client.APIVersion(), other.APIVersion())
	}
}
