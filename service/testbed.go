package service

// RestorePolicy says whether the org runs tests when the original class is
// deployed again.
type RestorePolicy string

const (
	RunTests  RestorePolicy = "run-tests"
	SkipTests RestorePolicy = "skip-tests"
)

// Verdict is the outcome of the evaluation of a mutated class.
type Verdict struct {
	// NotCompilable is true when the org refused the mutated class.
	NotCompilable bool
	// Detail is the compile error.
	Detail string
	// Result is the test run, when the class was deployed.
	Result *TestRunResult
}

// BaselineCompileFailure is a test class that does not compile.
type BaselineCompileFailure struct {
	ClassName string
	Message   string
}

// Coverage fidelities.
const (
	FidelityPerTest   = "per-test"
	FidelityAggregate = "aggregate"
)

// Baseline is the outcome of the run of the tests against the original
// class.
type Baseline struct {
	Outcome            string
	TestsRan           int
	CompileFailures    []BaselineCompileFailure
	OtherFailureCount  int
	TestMethodsPerLine *LineTests
	// Fidelity is FidelityPerTest or FidelityAggregate.
	Fidelity string
	// ApplyMs and RunMs are the durations of the deployment of the
	// original class and of the test run, in milliseconds.
	ApplyMs float64
	RunMs   float64
}

// PrepareHooks are called as the baseline progresses.
type PrepareHooks struct {
	OnVerifying        func()
	OnVerified         func()
	OnBaselineStarting func()
}

// CompilationCheckFailedError reports that the original class could not be
// deployed again.
type CompilationCheckFailedError struct {
	Reason error
}

func (e *CompilationCheckFailedError) Error() string { return e.Reason.Error() }

func (e *CompilationCheckFailedError) Unwrap() error { return e.Reason }

// TestBed deploys versions of the class and runs tests against them.
type TestBed interface {
	// Prepare deploys the original class again, which checks that it
	// compiles, and runs the test classes of the perimeter with coverage.
	Prepare(original ApexClass, perimeter []string, hooks PrepareHooks) (*Baseline, error)
	// Evaluate deploys a mutated body and runs the tests.  tests is nil
	// when no test covers the line of the mutation.
	Evaluate(mutatedBody string, tests *TestSet) (Verdict, error)
	// Restore deploys the original class.
	Restore(policy RestorePolicy) error
}

// NamedError is an error the command reports under its own name, as the
// errors the sf CLI builds from a message key.
type NamedError struct {
	Name    string
	Message string
}

func (e *NamedError) Error() string { return e.Message }
