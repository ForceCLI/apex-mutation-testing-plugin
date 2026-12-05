// Package service runs mutation testing of one Apex class: it reads the
// class, runs the tests once for coverage, generates mutants, deploys each
// mutant and runs the tests that cover it, and restores the class.  It is
// a port of src/service, src/port and src/type of apex-mutation-testing
// 1.8.0.
package service

import (
	"sort"
	"strings"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
)

// ApexClass is an Apex class of the org.
type ApexClass struct {
	ID   string
	Body string
}

// Parameter holds the options of a run.  A nil slice or pointer is an
// option that was not given.
type Parameter struct {
	ApexClassName      string
	ApexTestClassNames []string
	ApexTestSuiteNames []string
	ReportDir          string
	DryRun             bool
	IncludeMutators    []string
	ExcludeMutators    []string
	IncludeTestMethods []string
	ExcludeTestMethods []string
	Threshold          *float64
	// ConfigFile is empty when no file was named.
	ConfigFile       string
	SkipPatterns     []string
	Lines            []string
	MutationGrouping *bool
	// TestClassOrigins maps a lower-cased test class name to the suites
	// that contributed it.  A class named with --test-class has no entry.
	TestClassOrigins map[string][]string
}

// Mutant statuses.
const (
	StatusKilled       = "Killed"
	StatusSurvived     = "Survived"
	StatusNoCoverage   = "NoCoverage"
	StatusCompileError = "CompileError"
	StatusRuntimeError = "RuntimeError"
	StatusPending      = "Pending"
)

// Position is a line and a column, both counted from 1.
type Position struct {
	Line   int
	Column int
}

// Location is the source range of a mutant.  End is exclusive.
type Location struct {
	Start Position
	End   Position
}

// Attribution records the tests that ran against a mutant.
type Attribution struct {
	// CoveredBy is sorted and not empty.
	CoveredBy []string
	// KilledBy is sorted and may be empty.
	KilledBy       []string
	TestsCompleted int
}

// Mutant is the outcome of one mutation.
type Mutant struct {
	ID           string
	MutatorName  string
	Status       string
	StatusReason string
	// Attribution is nil when the mutant did not run.
	Attribution *Attribution
	Location    Location
	Replacement string
	Original    string
}

// Result is the outcome of a run.
type Result struct {
	SourceFile        string
	SourceFileContent string
	TestFiles         []string
	Mutants           []Mutant
}

// TestMethodCoverage is the coverage of one class by one test method.
type TestMethodCoverage struct {
	ClassName      string
	TestMethodName string
	// CoveredLines is nil when the org reported no line detail.
	CoveredLines []int
}

// TestMethodResult is the outcome of one test method.
type TestMethodResult struct {
	ClassName  string
	MethodName string
	Outcome    string
	Coverage   []TestMethodCoverage
}

// ClassCoverage is the aggregate coverage of one class.
type ClassCoverage struct {
	ClassName    string
	CoveredLines []int
}

// TestRunResult is the outcome of a test run.
type TestRunResult struct {
	Outcome       string
	Tests         []TestMethodResult
	ClassCoverage []ClassCoverage
}

// Reasons a test class is not used.
const (
	ReasonNotFound       = "not-found"
	ReasonNotAccessible  = "not-accessible"
	ReasonDoesNotCompile = "does-not-compile"
	ReasonNoCoverage     = "no-coverage"
)

// SkippedTestClass is a test class of the perimeter that is not used.
type SkippedTestClass struct {
	ClassName string
	Reason    string
	// Detail is the compile error of a class that does not compile.
	Detail     string
	SuiteNames []string
}

// AttachSuiteProvenance sets the suites that contributed each skipped
// class.
func AttachSuiteProvenance(skipped []SkippedTestClass, origins map[string][]string) []SkippedTestClass {
	result := make([]SkippedTestClass, len(skipped))
	for index, entry := range skipped {
		if suites, ok := origins[strings.ToLower(entry.ClassName)]; ok {
			entry.SuiteNames = suites
		}
		result[index] = entry
	}
	return result
}

// ReducePerimeter returns the perimeter without the skipped classes, in
// the same order.  Class names are compared exactly: every skipped entry
// carries the name as the perimeter has it.
func ReducePerimeter(perimeter []string, skipped []SkippedTestClass) []string {
	dropped := map[string]bool{}
	for _, entry := range skipped {
		dropped[entry.ClassName] = true
	}
	reduced := []string{}
	for _, name := range perimeter {
		if !dropped[name] {
			reduced = append(reduced, name)
		}
	}
	return reduced
}

// QualifyTestMethod returns the id of a test method, "Class.method".
func QualifyTestMethod(className, methodName string) string {
	return className + "." + methodName
}

// TestClassOf returns the class of a test method id: the text before the
// last ".".
func TestClassOf(id string) string {
	index := strings.LastIndex(id, ".")
	if index < 0 {
		// A slice ending at -1 drops the last character in JavaScript.
		if id == "" {
			return ""
		}
		return id[:len(id)-1]
	}
	return id[:index]
}

// TestMethodOf returns the method of a test method id: the text after the
// last ".".
func TestMethodOf(id string) string {
	return id[strings.LastIndex(id, ".")+1:]
}

// TestItem is a test class and the methods of it to run.
type TestItem struct {
	ClassName   string
	TestMethods []string
}

// ToTestItems groups test method ids by class, keeping the order in which
// classes and methods first appear.
func ToTestItems(ids []string) []TestItem {
	var items []TestItem
	index := map[string]int{}
	for _, id := range ids {
		className := TestClassOf(id)
		position, ok := index[className]
		if !ok {
			position = len(items)
			index[className] = position
			items = append(items, TestItem{ClassName: className})
		}
		items[position].TestMethods = append(items[position].TestMethods, TestMethodOf(id))
	}
	return items
}

// TestSet is a set of test method ids that keeps the order of insertion.
// The order decides which group of mutations the grouping builds first.
type TestSet struct {
	ids  []string
	seen map[string]bool
}

// NewTestSet returns a set of the given ids.
func NewTestSet(ids ...string) *TestSet {
	set := &TestSet{seen: map[string]bool{}}
	for _, id := range ids {
		set.Add(id)
	}
	return set
}

func (s *TestSet) Add(id string) {
	if !s.seen[id] {
		s.seen[id] = true
		s.ids = append(s.ids, id)
	}
}

// Has reports whether id is in the set.  A nil set is empty.
func (s *TestSet) Has(id string) bool { return s != nil && s.seen[id] }

// Len returns the number of ids.  A nil set is empty.
func (s *TestSet) Len() int {
	if s == nil {
		return 0
	}
	return len(s.ids)
}

// IDs returns the ids in the order of insertion.
func (s *TestSet) IDs() []string {
	if s == nil {
		return nil
	}
	return s.ids
}

// Sorted returns the ids in the order of their UTF-16 code units, as
// JavaScript's Array.prototype.sort orders strings.
func (s *TestSet) Sorted() []string {
	sorted := append([]string{}, s.IDs()...)
	sortStrings(sorted)
	return sorted
}

// sortStrings sorts by UTF-16 code units.  For text without characters
// outside the Basic Multilingual Plane this is the order of the bytes.
func sortStrings(values []string) {
	sort.SliceStable(values, func(i, j int) bool { return lessUTF16(values[i], values[j]) })
}

func lessUTF16(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	for index := 0; index < len(ra) && index < len(rb); index++ {
		if ra[index] == rb[index] {
			continue
		}
		ua, ub := firstUnit(ra[index]), firstUnit(rb[index])
		if ua != ub {
			return ua < ub
		}
		return ra[index] < rb[index]
	}
	return len(ra) < len(rb)
}

// firstUnit returns the first UTF-16 code unit of a character.
func firstUnit(r rune) rune {
	if r >= 0x10000 {
		return 0xD800 + ((r - 0x10000) >> 10)
	}
	return r
}

// LineTests maps a line of the class to the tests that cover it, in the
// order the lines were first recorded.
type LineTests struct {
	lines []int
	tests map[int]*TestSet
}

// NewLineTests returns an empty map.
func NewLineTests() *LineTests {
	return &LineTests{tests: map[int]*TestSet{}}
}

// Add records that a test covers a line.
func (l *LineTests) Add(line int, id string) {
	l.ensure(line).Add(id)
}

func (l *LineTests) ensure(line int) *TestSet {
	set, ok := l.tests[line]
	if !ok {
		set = NewTestSet()
		l.tests[line] = set
		l.lines = append(l.lines, line)
	}
	return set
}

// Set records the tests of a line, replacing those recorded before.
func (l *LineTests) Set(line int, tests *TestSet) {
	if _, ok := l.tests[line]; !ok {
		l.lines = append(l.lines, line)
	}
	l.tests[line] = tests
}

// Get returns the tests of a line, or nil when the line is not covered.
func (l *LineTests) Get(line int) *TestSet { return l.tests[line] }

// Lines returns the covered lines in the order they were recorded.
func (l *LineTests) Lines() []int { return l.lines }

// Covered returns the covered lines as a set.
func (l *LineTests) Covered() map[int]bool {
	covered := make(map[int]bool, len(l.lines))
	for _, line := range l.lines {
		covered[line] = true
	}
	return covered
}

// TypeDependencies are the types a class refers to.
type TypeDependencies struct {
	ApexClasses []string
	// SObjects holds standard and custom objects.
	SObjects []string
}

// TestSuiteMember is a class of a test suite.
type TestSuiteMember struct {
	SuiteName string
	ClassName string
}

// SourceProvider reads classes and test suites.
type SourceProvider interface {
	ClassExists(name string) (bool, error)
	ReadClass(name string) (ApexClass, error)
	ListDependencies(apexClass ApexClass) (TypeDependencies, error)
	// AssessPerimeter returns the test classes that cannot be used.
	AssessPerimeter(names []string) ([]SkippedTestClass, error)
	ReadTestSuiteMembers(suiteNames []string) ([]TestSuiteMember, error)
	ReadExistingTestSuiteNames(suiteNames []string) ([]string, error)
}

// Engine is what a run needs from the org.
type Engine struct {
	Source  SourceProvider
	Schema  apextype.SchemaProvider
	TestBed TestBed
	// Close waits for the requests still in progress.  It may be nil.
	Close func()
}
