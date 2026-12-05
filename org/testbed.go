package org

import (
	"errors"
	"time"

	"github.com/ForceCLI/apex-mutation-testing-plugin/service"
	"github.com/ForceCLI/apex-mutation-testing-plugin/sfapi"
)

// TestBed deploys versions of one class to the org and runs tests against
// them.
type TestBed struct {
	repository    *ClassRepository
	runner        *TestRunner
	conn          sfapi.Conn
	apexClassName string
	original      *service.ApexClass
	now           func() time.Time
}

func NewTestBed(repository *ClassRepository, runner *TestRunner, conn sfapi.Conn, apexClassName string) *TestBed {
	return &TestBed{repository: repository, runner: runner, conn: conn, apexClassName: apexClassName, now: time.Now}
}

func (b *TestBed) elapsedMs(start time.Time) float64 {
	return float64(b.now().Sub(start)) / float64(time.Millisecond)
}

// aggregateCoverageOnly reports whether the org is set to store aggregate
// coverage only, in which case it records no coverage for each test.
func (b *TestBed) aggregateCoverageOnly() (bool, error) {
	records, err := b.conn.ToolingQuery("SELECT IsAggregateCodeCoverageOnlyEnabled FROM ApexSettings")
	if err != nil {
		return false, err
	}
	if len(records) == 0 {
		return false, nil
	}
	enabled, _ := records[0]["IsAggregateCodeCoverageOnlyEnabled"].(bool)
	return enabled, nil
}

func (b *TestBed) Prepare(original service.ApexClass, perimeter []string, hooks service.PrepareHooks) (*service.Baseline, error) {
	b.original = &original
	hooks.OnVerifying()
	start := b.now()
	if err := b.repository.Update(original, service.RunTests); err != nil {
		return nil, &service.CompilationCheckFailedError{Reason: err}
	}
	applyMs := b.elapsedMs(start)
	hooks.OnVerified()

	aggregateOnly, err := b.aggregateCoverageOnly()
	if err != nil {
		return nil, err
	}
	var strategy service.CoverageStrategy = service.NewPerTestCoverageStrategy(b.apexClassName)
	if aggregateOnly {
		strategy = service.NewAggregateCoverageStrategy(b.apexClassName)
	}
	hooks.OnBaselineStarting()
	start = b.now()
	result, err := b.runner.TestMethodsPerLines(perimeter, strategy)
	if err != nil {
		return nil, err
	}
	return &service.Baseline{
		Outcome:            result.Outcome,
		TestsRan:           result.TestsRan,
		CompileFailures:    result.CompileFailures,
		OtherFailureCount:  result.OtherFailureCount,
		TestMethodsPerLine: result.TestMethodsPerLine,
		Fidelity:           strategy.Fidelity(),
		ApplyMs:            applyMs,
		RunMs:              b.elapsedMs(start),
	}, nil
}

func (b *TestBed) requireOriginal() (*service.ApexClass, error) {
	if b.original == nil {
		return nil, errors.New("OrgMutationTestBed: prepare() must run before evaluate() or restore()")
	}
	return b.original, nil
}

func (b *TestBed) Evaluate(mutatedBody string, tests *service.TestSet) (service.Verdict, error) {
	original, err := b.requireOriginal()
	if err != nil {
		return service.Verdict{}, err
	}
	if err := b.repository.Update(service.ApexClass{ID: original.ID, Body: mutatedBody}, service.RunTests); err != nil {
		var failed *DeploymentFailedError
		if errors.As(err, &failed) {
			return service.Verdict{NotCompilable: true, Detail: failed.Message}, nil
		}
		return service.Verdict{}, err
	}
	result, err := b.runner.RunTestMethods(tests)
	if err != nil {
		return service.Verdict{}, err
	}
	return service.Verdict{Result: result}, nil
}

func (b *TestBed) Restore(policy service.RestorePolicy) error {
	original, err := b.requireOriginal()
	if err != nil {
		return err
	}
	return b.repository.Update(*original, policy)
}

// NewEngine returns the implementations of the interfaces of a run for an
// org.  onSyncFallback is called the first time a synchronous test run
// fails and is run again asynchronously; it may be nil.  Close waits for
// the requests the engine started without waiting for their answers.
func NewEngine(conn sfapi.Conn, apexClassName string, onSyncFallback func(err error)) service.Engine {
	repository := NewClassRepository(conn, PollOptions{})
	runner := NewTestRunner(conn)
	runner.OnSyncFallback = onSyncFallback
	return service.Engine{
		Source:  NewSourceProvider(repository, conn),
		Schema:  NewSchemaProvider(conn),
		TestBed: NewTestBed(repository, runner, conn, apexClassName),
		Close:   repository.Wait,
	}
}
