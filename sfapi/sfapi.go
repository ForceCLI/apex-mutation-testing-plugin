// Package sfapi makes the Salesforce API requests the mutation testing
// command needs: Tooling API queries and record changes, sObject
// describes and Apex test runs.
package sfapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Record is a Salesforce record or any other JSON object of the API.
type Record = map[string]any

// QueryResult is one page of a query.
type QueryResult struct {
	TotalSize      int      `json:"totalSize"`
	Done           bool     `json:"done"`
	NextRecordsURL string   `json:"nextRecordsUrl"`
	Records        []Record `json:"records"`
}

// Field is a field of a describe result.
type Field struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// DescribeResult is the description of an sObject.
type DescribeResult struct {
	Name   string  `json:"name"`
	Fields []Field `json:"fields"`
}

// TestItem names a test class and, optionally, the methods of it to run.
type TestItem struct {
	ClassName   string   `json:"className"`
	TestMethods []string `json:"testMethods,omitempty"`
}

// TestRequest is the body of a test run request.
type TestRequest struct {
	Tests []TestItem `json:"tests"`
	// TestLevel is sent with asynchronous runs only.
	TestLevel        string `json:"testLevel,omitempty"`
	SkipCodeCoverage bool   `json:"skipCodeCoverage"`
	MaxFailedTests   int    `json:"maxFailedTests"`
}

// SyncTestMethod is a success or a failure of a synchronous test run.
// MethodName is nil in the failure the API reports for a test class that
// does not compile.
type SyncTestMethod struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	MethodName *string  `json:"methodName"`
	Namespace  *string  `json:"namespace"`
	Message    *string  `json:"message"`
	StackTrace *string  `json:"stackTrace"`
	Time       *float64 `json:"time"`
}

// SyncTestResult is the response of a synchronous test run.
type SyncTestResult struct {
	NumTestsRun int              `json:"numTestsRun"`
	NumFailures int              `json:"numFailures"`
	TotalTime   float64          `json:"totalTime"`
	Successes   []SyncTestMethod `json:"successes"`
	Failures    []SyncTestMethod `json:"failures"`
}

// Conn is a connection to an org.
type Conn interface {
	// ToolingQuery returns all the records of a Tooling API query,
	// reading every page.
	ToolingQuery(soql string) ([]Record, error)
	// ToolingCreate creates a Tooling API record and returns its id.
	ToolingCreate(sobject string, fields Record) (string, error)
	ToolingRetrieve(sobject, id string) (Record, error)
	ToolingDelete(sobject, id string) error
	Describe(sobject string) (*DescribeResult, error)
	RunTestsSynchronous(request TestRequest) (*SyncTestResult, error)
	// RunTestsAsynchronous starts a test run and returns its id.
	RunTestsAsynchronous(request TestRequest) (string, error)
	// MaxAPIVersion returns the highest API version of the org, written
	// like "67.0".
	MaxAPIVersion() (string, error)
	// WithAPIVersion returns a connection to the same org that uses
	// another API version.
	WithAPIVersion(version string) Conn
	InstanceURL() string
	APIVersion() string
}

// APIError is an error response of the API.  Its text is the message of
// the first error of the response.
type APIError struct {
	Status    int
	ErrorCode string
	Message   string
	Fields    []string
}

func (e *APIError) Error() string { return e.Message }

// Client is a Conn over HTTP with a bearer access token.
type Client struct {
	instanceURL string
	accessToken string
	apiVersion  string
	http        *http.Client
}

// NewClient returns a connection to the org at instanceURL.  apiVersion
// is written like "67.0".
func NewClient(instanceURL, accessToken, apiVersion string) *Client {
	return &Client{
		instanceURL: strings.TrimRight(instanceURL, "/"),
		accessToken: accessToken,
		apiVersion:  strings.TrimPrefix(apiVersion, "v"),
		// A synchronous test run answers when the tests have finished.
		http: &http.Client{Timeout: 30 * time.Minute},
	}
}

func (c *Client) InstanceURL() string { return c.instanceURL }

func (c *Client) APIVersion() string { return c.apiVersion }

func (c *Client) WithAPIVersion(version string) Conn {
	copied := *c
	copied.apiVersion = strings.TrimPrefix(version, "v")
	return &copied
}

func (c *Client) base() string {
	return c.instanceURL + "/services/data/v" + c.apiVersion
}

func (c *Client) do(method, target string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, target, reader)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+c.accessToken)
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	if response.StatusCode >= 400 {
		var failures []struct {
			ErrorCode string   `json:"errorCode"`
			Message   string   `json:"message"`
			Fields    []string `json:"fields"`
		}
		if json.Unmarshal(content, &failures) == nil && len(failures) > 0 {
			return &APIError{Status: response.StatusCode, ErrorCode: failures[0].ErrorCode, Message: failures[0].Message, Fields: failures[0].Fields}
		}
		return &APIError{Status: response.StatusCode, Message: fmt.Sprintf("%s: %s", response.Status, strings.TrimSpace(string(content)))}
	}
	if out == nil || len(content) == 0 {
		return nil
	}
	return json.Unmarshal(content, out)
}

func (c *Client) ToolingQuery(soql string) ([]Record, error) {
	var page QueryResult
	if err := c.do(http.MethodGet, c.base()+"/tooling/query?q="+url.QueryEscape(soql), nil, &page); err != nil {
		return nil, err
	}
	records := page.Records
	for !page.Done && page.NextRecordsURL != "" {
		next := page.NextRecordsURL
		page = QueryResult{}
		if err := c.do(http.MethodGet, c.instanceURL+next, nil, &page); err != nil {
			return nil, err
		}
		records = append(records, page.Records...)
	}
	return records, nil
}

func (c *Client) ToolingCreate(sobject string, fields Record) (string, error) {
	var result struct {
		ID      string `json:"id"`
		Success bool   `json:"success"`
		Errors  []struct {
			StatusCode string `json:"statusCode"`
			Message    string `json:"message"`
		} `json:"errors"`
	}
	if err := c.do(http.MethodPost, c.base()+"/tooling/sobjects/"+url.PathEscape(sobject), fields, &result); err != nil {
		return "", err
	}
	if !result.Success && len(result.Errors) > 0 {
		return "", &APIError{ErrorCode: result.Errors[0].StatusCode, Message: result.Errors[0].Message}
	}
	return result.ID, nil
}

func (c *Client) ToolingRetrieve(sobject, id string) (Record, error) {
	var record Record
	if err := c.do(http.MethodGet, c.base()+"/tooling/sobjects/"+url.PathEscape(sobject)+"/"+url.PathEscape(id), nil, &record); err != nil {
		return nil, err
	}
	return record, nil
}

func (c *Client) ToolingDelete(sobject, id string) error {
	return c.do(http.MethodDelete, c.base()+"/tooling/sobjects/"+url.PathEscape(sobject)+"/"+url.PathEscape(id), nil, nil)
}

func (c *Client) Describe(sobject string) (*DescribeResult, error) {
	var result DescribeResult
	if err := c.do(http.MethodGet, c.base()+"/sobjects/"+url.PathEscape(sobject)+"/describe", nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) RunTestsSynchronous(request TestRequest) (*SyncTestResult, error) {
	var result SyncTestResult
	if err := c.do(http.MethodPost, c.base()+"/tooling/runTestsSynchronous", request, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) RunTestsAsynchronous(request TestRequest) (string, error) {
	var raw json.RawMessage
	if err := c.do(http.MethodPost, c.base()+"/tooling/runTestsAsynchronous", request, &raw); err != nil {
		return "", err
	}
	var id string
	if err := json.Unmarshal(raw, &id); err != nil {
		return "", fmt.Errorf("unexpected response of runTestsAsynchronous: %s", strings.TrimSpace(string(raw)))
	}
	return id, nil
}

func (c *Client) MaxAPIVersion() (string, error) {
	var versions []struct {
		Version string `json:"version"`
	}
	if err := c.do(http.MethodGet, c.instanceURL+"/services/data", nil, &versions); err != nil {
		return "", err
	}
	best, bestNumber := "", -1.0
	for _, each := range versions {
		number, err := strconv.ParseFloat(each.Version, 64)
		if err == nil && number > bestNumber {
			best, bestNumber = each.Version, number
		}
	}
	if best == "" {
		return "", fmt.Errorf("the org listed no API version")
	}
	return best, nil
}
