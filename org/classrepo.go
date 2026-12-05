// Package org implements the interfaces of package service against a
// Salesforce org.  It is a port of src/adapter/org of apex-mutation-testing
// 1.8.0 and of the parts of @salesforce/apex-node 9.0.3 that it calls to
// run tests.
package org

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/ForceCLI/apex-mutation-testing-plugin/service"
	"github.com/ForceCLI/apex-mutation-testing-plugin/sfapi"
)

const (
	defaultPollInitialInterval = 100 * time.Millisecond
	defaultPollMaxInterval     = 2 * time.Second
	defaultPollTimeout         = 5 * time.Minute
	pollBackoffFactor          = 1.5

	identityQueryChunkSize       = 200
	maxConcurrentIdentityQueries = 25
)

var terminalStates = map[string]bool{"Completed": true, "Failed": true, "Error": true, "Aborted": true}

// PollOptions set how the state of a deployment is polled.  A zero value
// selects the default: 100 ms at first, each interval 1.5 times the one
// before up to 2 s, for 5 minutes.
type PollOptions struct {
	InitialInterval time.Duration
	MaxInterval     time.Duration
	Timeout         time.Duration
}

// PollTimeoutError reports that a deployment did not end in time.
type PollTimeoutError struct {
	RequestID string
	LastState string
}

func (e *PollTimeoutError) Error() string {
	return fmt.Sprintf("Tooling API ContainerAsyncRequest %s did not reach a terminal state within the poll timeout (last state: %s)", e.RequestID, e.LastState)
}

// DeploymentFailedError reports that the org refused a class body.
type DeploymentFailedError struct {
	Message string
}

func (e *DeploymentFailedError) Error() string { return e.Message }

// ClassIdentity is the name and the namespace of a class.
type ClassIdentity struct {
	Name            string
	NamespacePrefix string
}

// Dependency is a row of MetadataComponentDependency.
type Dependency struct {
	RefMetadataComponentName string
	RefMetadataComponentType string
}

// ClassRepository reads and deploys Apex classes through the Tooling API.
type ClassRepository struct {
	conn    sfapi.Conn
	poll    PollOptions
	sleep   func(time.Duration)
	now     func() time.Time
	deletes sync.WaitGroup
}

func NewClassRepository(conn sfapi.Conn, poll PollOptions) *ClassRepository {
	return &ClassRepository{conn: conn, poll: poll, sleep: time.Sleep, now: time.Now}
}

// quote writes a SOQL string literal.
func quote(value string) string {
	return "'" + strings.ReplaceAll(strings.ReplaceAll(value, `\`, `\\`), `'`, `\'`) + "'"
}

func quoteList(values []string) string {
	quoted := make([]string, len(values))
	for index, value := range values {
		quoted[index] = quote(value)
	}
	return strings.Join(quoted, ", ")
}

func text(record sfapi.Record, field string) string {
	value, _ := record[field].(string)
	return value
}

// Read returns the fields of the class without a namespace that has the
// name, or nil when there is none.
func (r *ClassRepository) Read(name string, fields ...string) (sfapi.Record, error) {
	if len(fields) == 0 {
		fields = []string{"Id", "Name", "Body"}
	}
	records, err := r.conn.ToolingQuery(fmt.Sprintf("SELECT %s FROM ApexClass WHERE Name = %s AND NamespacePrefix = ''", strings.Join(fields, ", "), quote(name)))
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, nil
	}
	return records[0], nil
}

// ReadIdentities returns the classes that have one of the names, in any
// namespace.  The names are queried 200 at a time, with at most 25 queries
// in progress.
func (r *ClassRepository) ReadIdentities(names []string) ([]ClassIdentity, error) {
	var chunks [][]string
	for start := 0; start < len(names); start += identityQueryChunkSize {
		chunks = append(chunks, names[start:min(start+identityQueryChunkSize, len(names))])
	}
	rows := make([][]ClassIdentity, len(chunks))
	err := forEachLimited(len(chunks), maxConcurrentIdentityQueries, func(index int) error {
		records, err := r.conn.ToolingQuery(fmt.Sprintf("SELECT Name, NamespacePrefix FROM ApexClass WHERE Name IN (%s)", quoteList(chunks[index])))
		if err != nil {
			return err
		}
		for _, record := range records {
			rows[index] = append(rows[index], ClassIdentity{Name: text(record, "Name"), NamespacePrefix: text(record, "NamespacePrefix")})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var identities []ClassIdentity
	for _, chunk := range rows {
		identities = append(identities, chunk...)
	}
	return identities, nil
}

// forEachLimited calls work for each index below count, with at most limit
// calls in progress, and returns the error of the lowest index that
// failed.
func forEachLimited(count, limit int, work func(index int) error) error {
	failures := make([]error, count)
	slots := make(chan struct{}, limit)
	var group sync.WaitGroup
	for index := 0; index < count; index++ {
		group.Add(1)
		slots <- struct{}{}
		go func() {
			defer group.Done()
			defer func() { <-slots }()
			failures[index] = work(index)
		}()
	}
	group.Wait()
	for _, err := range failures {
		if err != nil {
			return err
		}
	}
	return nil
}

// Dependencies returns the components the class refers to.
func (r *ClassRepository) Dependencies(classID string) ([]Dependency, error) {
	records, err := r.conn.ToolingQuery("SELECT RefMetadataComponentName, RefMetadataComponentType FROM MetadataComponentDependency WHERE MetadataComponentId = " + quote(classID))
	if err != nil {
		return nil, err
	}
	dependencies := make([]Dependency, len(records))
	for index, record := range records {
		dependencies[index] = Dependency{
			RefMetadataComponentName: text(record, "RefMetadataComponentName"),
			RefMetadataComponentType: text(record, "RefMetadataComponentType"),
		}
	}
	return dependencies, nil
}

// Update deploys a class body: it creates a MetadataContainer with one
// ApexClassMember and a ContainerAsyncRequest, waits for the request to
// end, and deletes the container.  With service.RunTests the org runs the
// tests of the class during the deployment.  A request that ends in the
// state Failed is a DeploymentFailedError; the other states are not
// errors.
func (r *ClassRepository) Update(apexClass service.ApexClass, policy service.RestorePolicy) error {
	containerID, err := r.conn.ToolingCreate("MetadataContainer", sfapi.Record{"Name": fmt.Sprintf("MutationTest_%d", r.now().UnixMilli())})
	if err != nil {
		return err
	}
	if containerID == "" {
		return errors.New("MetadataContainer did not return an ID")
	}
	// The deployment does not wait for the deletion of its container, and
	// a deletion that fails is ignored: the org deletes a container that
	// remains after 24 hours.
	defer func() {
		r.deletes.Add(1)
		go func() {
			defer r.deletes.Done()
			r.conn.ToolingDelete("MetadataContainer", containerID)
		}()
	}()

	if _, err := r.conn.ToolingCreate("ApexClassMember", sfapi.Record{
		"MetadataContainerId": containerID,
		"ContentEntityId":     apexClass.ID,
		"Body":                apexClass.Body,
	}); err != nil {
		return err
	}
	requestID, err := r.conn.ToolingCreate("ContainerAsyncRequest", sfapi.Record{
		"IsCheckOnly":         false,
		"MetadataContainerId": containerID,
		"IsRunTests":          policy == service.RunTests,
	})
	if err != nil {
		return err
	}
	if requestID == "" {
		return errors.New("ContainerAsyncRequest did not return an ID")
	}
	result, err := r.pollForCompletion(requestID)
	if err != nil {
		return err
	}
	if text(result, "State") == "Failed" {
		return &DeploymentFailedError{Message: "Deployment failed:\n" + deploymentErrors(result)}
	}
	return nil
}

// Wait returns when the container deletions in progress have ended.
func (r *ClassRepository) Wait() { r.deletes.Wait() }

func deploymentErrors(result sfapi.Record) string {
	details, _ := result["DeployDetails"].(map[string]any)
	if messages, ok := details["allComponentMessages"].([]any); ok {
		lines := make([]string, len(messages))
		for index, each := range messages {
			message, _ := each.(map[string]any)
			lines[index] = fmt.Sprintf("[%s:%s:%s] %s", display(message, "fileName"), display(message, "lineNumber"), display(message, "columnNumber"), display(message, "problem"))
		}
		return strings.Join(lines, "\n")
	}
	if message := text(result, "ErrorMsg"); message != "" {
		return message
	}
	return "Unknown error"
}

// display writes a field of a JSON object as a JavaScript template
// literal does.
func display(object map[string]any, field string) string {
	value, present := object[field]
	switch typed := value.(type) {
	case nil:
		if present {
			return "null"
		}
		return "undefined"
	case string:
		return typed
	case float64:
		if typed == math.Trunc(typed) {
			return fmt.Sprintf("%d", int64(typed))
		}
	}
	return fmt.Sprint(value)
}

func (r *ClassRepository) pollForCompletion(requestID string) (sfapi.Record, error) {
	interval := r.poll.InitialInterval
	if interval == 0 {
		interval = defaultPollInitialInterval
	}
	maxInterval := r.poll.MaxInterval
	if maxInterval == 0 {
		maxInterval = defaultPollMaxInterval
	}
	timeout := r.poll.Timeout
	if timeout == 0 {
		timeout = defaultPollTimeout
	}
	deadline := r.now().Add(timeout)
	for {
		result, err := r.conn.ToolingRetrieve("ContainerAsyncRequest", requestID)
		if err != nil {
			return nil, err
		}
		state := text(result, "State")
		if terminalStates[state] {
			return result, nil
		}
		if r.now().After(deadline) {
			return nil, &PollTimeoutError{RequestID: requestID, LastState: display(result, "State")}
		}
		r.sleep(interval)
		interval = min(time.Duration(math.Floor(float64(interval/time.Millisecond)*pollBackoffFactor))*time.Millisecond, maxInterval)
	}
}
