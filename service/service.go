package service

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/ForceCLI/apex-mutation-testing-plugin/apextype"
	"github.com/ForceCLI/apex-mutation-testing-plugin/messages"
	"github.com/ForceCLI/apex-mutation-testing-plugin/mutator"
)

// Spinner prints an action and, when it ends, its outcome.
type Spinner interface {
	Start(action string)
	// Stop ends the action with a message, or with the default message
	// when there is none.
	Stop(message ...string)
}

// Progress shows how many mutations have been evaluated.
type Progress interface {
	Start(total int, info string)
	Update(completed int, info string)
	Finish(info string)
	Stop()
}

// MutationTestingService runs mutation testing of one class.
type MutationTestingService struct {
	progress Progress
	spinner  Spinner
	engine   Engine
	messages *messages.Messages
	// Warn receives a warning about an unknown mutator name.  It may be
	// nil.
	Warn func(message string)

	apexClassName      string
	apexTestClassNames []string
	dryRun             bool
	includeMutators    []string
	excludeMutators    []string
	includeTestMethods []string
	excludeTestMethods []string
	skipPatterns       []mutator.SkipPattern
	allowedLines       map[int]bool
	groupingEnabled    bool
	testClassOrigins   map[string][]string
	apexClassContent   string
}

// NewMutationTestingService returns a service for the resolved parameter.
// It compiles the skip patterns and reads the line ranges.
func NewMutationTestingService(progress Progress, spinner Spinner, engine Engine, parameter Parameter, m *messages.Messages) (*MutationTestingService, error) {
	skipPatterns, err := CompileSkipPatterns(parameter.SkipPatterns)
	if err != nil {
		return nil, err
	}
	allowedLines, err := ParseLineRanges(parameter.Lines)
	if err != nil {
		return nil, err
	}
	return &MutationTestingService{
		progress:           progress,
		spinner:            spinner,
		engine:             engine,
		messages:           m,
		apexClassName:      parameter.ApexClassName,
		apexTestClassNames: parameter.ApexTestClassNames,
		dryRun:             parameter.DryRun,
		includeMutators:    parameter.IncludeMutators,
		excludeMutators:    parameter.ExcludeMutators,
		includeTestMethods: parameter.IncludeTestMethods,
		excludeTestMethods: parameter.ExcludeTestMethods,
		skipPatterns:       skipPatterns,
		allowedLines:       allowedLines,
		groupingEnabled:    parameter.MutationGrouping != nil && *parameter.MutationGrouping,
		testClassOrigins:   parameter.TestClassOrigins,
	}, nil
}

func (s *MutationTestingService) testClassPerimeter() string {
	return strings.Join(s.apexTestClassNames, ", ")
}

// Process runs the mutation testing and returns the outcome of each
// mutant.  A dry run returns the mutants without evaluating them.
func (s *MutationTestingService) Process() (*Result, error) {
	apexClass, err := s.fetchApexClass()
	if err != nil {
		return nil, err
	}
	registry, parsed, err := s.discoverTypes(apexClass)
	if err != nil {
		return nil, err
	}
	baseline, testMethodsPerLine, retained, err := s.runBaselineTests(apexClass)
	if err != nil {
		return nil, err
	}
	if len(testMethodsPerLine.Lines()) == 0 {
		return nil, errors.New(s.messages.Get("error.noCoverage", s.apexClassName, s.testClassPerimeter()))
	}
	generator, mutations, err := s.generateMutations(apexClass, testMethodsPerLine.Covered(), registry, parsed)
	if err != nil {
		return nil, err
	}
	if s.dryRun {
		s.displayTimeEstimate(baseline.ApplyMs, baseline.RunMs, len(mutations), len(mutations))
		return s.buildDryRunResult(apexClass, mutations, retained)
	}
	groups, err := s.planGroups(mutations, testMethodsPerLine)
	if err != nil {
		return nil, err
	}
	s.displayTimeEstimate(baseline.ApplyMs, baseline.RunMs, len(mutations), len(groups))

	result, loopErr := s.executeMutationLoop(apexClass, mutations, groups, generator, parsed, testMethodsPerLine, retained)
	if loopErr != nil {
		s.progress.Stop()
		// The class is restored without running tests: the run has
		// already failed.
		if rollbackErr := s.rollback(SkipTests); rollbackErr != nil {
			return nil, fmt.Errorf("%s\nError: %s", loopErr.Error(), rollbackErr.Error())
		}
		return nil, loopErr
	}
	if err := s.rollback(RunTests); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *MutationTestingService) planGroups(mutations []*mutator.Mutation, testMethodsPerLine *LineTests) ([]MutationGroup, error) {
	if !s.groupingEnabled {
		groups := make([]MutationGroup, len(mutations))
		for index, mutation := range mutations {
			groups[index] = MutationGroup{
				Mutations:   []*mutator.Mutation{mutation},
				TestMethods: testMethodsPerLine.Get(mutation.Start.GetLine()),
			}
		}
		return groups, nil
	}
	s.spinner.Start(fmt.Sprintf("Grouping %d mutations to minimize deployments", len(mutations)))
	grouping := GroupMutations(mutations, testMethodsPerLine)
	groups := grouping.Groups
	exact, err := SolveColoring(SolveColoringInput{
		Adjacency:      grouping.Adjacency,
		N:              len(mutations),
		LowerBound:     grouping.LowerBound,
		DsaturColors:   len(grouping.Groups),
		Witness:        grouping.Witness,
		DsaturColoring: grouping.Coloring,
	})
	if err != nil {
		return nil, err
	}
	useExact, suffix := DecideExactOutcome(exact, len(grouping.Groups))
	if useExact {
		groups = AssembleGroups(mutations, grouping.Tests, exact.Coloring)
	}
	savings := roundHalfUp((1 - float64(len(groups))/float64(len(mutations))) * 100)
	s.spinner.Stop(s.messages.Get("info.groupingPlan", len(mutations), len(groups), savings, grouping.LowerBound, suffix))
	return groups, nil
}

// roundHalfUp rounds as JavaScript's Math.round does: a half rounds
// toward positive infinity.
func roundHalfUp(value float64) int {
	return int(math.Floor(value + 0.5))
}

// CalculateScore returns the percentage of the mutants that compiled that
// were killed.  A mutant whose evaluation ended with an error counts as
// killed.  The score is 0 when no mutant compiled.
func CalculateScore(result *Result) float64 {
	valid, killed := 0, 0
	for _, mutant := range result.Mutants {
		if mutant.Status == StatusCompileError {
			continue
		}
		valid++
		if mutant.Status == StatusKilled || mutant.Status == StatusRuntimeError {
			killed++
		}
	}
	if valid == 0 {
		return 0
	}
	return float64(killed) / float64(valid) * 100
}

// filterTestMethods keeps or removes the test methods the options name.
// A name without a class applies to that method of every class.  A line
// left without tests is no longer covered.
func (s *MutationTestingService) filterTestMethods(testMethodsPerLine *LineTests) *LineTests {
	names := s.includeTestMethods
	isInclude := names != nil
	if !isInclude {
		names = s.excludeTestMethods
		if names == nil {
			return testMethodsPerLine
		}
	}
	filter := map[string]bool{}
	for _, name := range names {
		filter[name] = true
	}
	filtered := NewLineTests()
	for _, line := range testMethodsPerLine.Lines() {
		for _, id := range testMethodsPerLine.Get(line).IDs() {
			matches := filter[id] || filter[TestMethodOf(id)]
			if matches == isInclude {
				filtered.Add(line, id)
			}
		}
	}
	return filtered
}

func (s *MutationTestingService) fetchApexClass() (ApexClass, error) {
	s.spinner.Start(fmt.Sprintf(`Fetching "%s" ApexClass content`, s.apexClassName))
	apexClass, err := s.engine.Source.ReadClass(s.apexClassName)
	if err != nil {
		return ApexClass{}, err
	}
	s.apexClassContent = apexClass.Body
	s.spinner.Stop("Done")
	return apexClass, nil
}

func (s *MutationTestingService) discoverTypes(apexClass ApexClass) (*apextype.Registry, *mutator.Parsed, error) {
	s.spinner.Start(fmt.Sprintf(`Analyzing class dependencies for "%s"`, s.apexClassName))
	dependencies, err := s.engine.Source.ListDependencies(apexClass)
	if err != nil {
		return nil, nil, err
	}
	matchers := []apextype.Matcher{
		apextype.NewClassMatcher(dependencies.ApexClasses),
		apextype.NewSObjectMatcher(dependencies.SObjects, s.engine.Schema),
	}
	// The class is parsed once: the tree is used again to generate the
	// mutations.
	parsed := mutator.Parse(apexClass.Body)
	registry, err := apextype.Discover(parsed.Tree, matchers)
	if err != nil {
		return nil, nil, err
	}
	s.spinner.Stop("Done")
	return registry, parsed, nil
}

func (s *MutationTestingService) runBaselineTests(apexClass ApexClass) (*Baseline, *LineTests, []string, error) {
	baseline, err := s.engine.TestBed.Prepare(apexClass, s.apexTestClassNames, PrepareHooks{
		OnVerifying: func() {
			s.spinner.Start(fmt.Sprintf(`Verifying "%s" apex class compilation`, s.apexClassName))
		},
		OnVerified: func() { s.spinner.Stop("Done") },
		OnBaselineStarting: func() {
			s.spinner.Start(fmt.Sprintf(`Executing "%s" tests to get coverage`, s.testClassPerimeter()))
		},
	})
	if err != nil {
		var compilation *CompilationCheckFailedError
		if errors.As(err, &compilation) {
			s.spinner.Stop()
			return nil, nil, nil, errors.New(s.messages.Get("error.compilabilityCheckFailed", s.apexClassName, compilation.Reason.Error()))
		}
		return nil, nil, nil, err
	}
	if err := s.assertUsableBaseline(baseline); err != nil {
		return nil, nil, nil, err
	}
	testMethodsPerLine := s.filterTestMethods(baseline.TestMethodsPerLine)
	retained, err := s.reducePerimeterFromBaseline(baseline, testMethodsPerLine)
	if err != nil {
		return nil, nil, nil, err
	}
	return baseline, testMethodsPerLine, retained, nil
}

func (s *MutationTestingService) assertUsableBaseline(baseline *Baseline) error {
	if baseline.OtherFailureCount > 0 {
		s.spinner.Stop()
		detail := ""
		if sentences := FormatSkippedTestClasses(s.toCompileSkips(baseline.CompileFailures), s.messages); len(sentences) > 0 {
			detail = strings.Join(sentences, "\n") + "\n"
		}
		return fmt.Errorf("Original tests failed! Cannot proceed with mutation testing.\nTest outcome: %s\nFailing tests: %d\n%s", baseline.Outcome, baseline.OtherFailureCount, detail)
	}
	if baseline.TestsRan == 0 {
		s.spinner.Stop()
		return fmt.Errorf("No tests were executed! Check that:\n- Test class(es) '%s' exist\n- Test methods have @IsTest annotation\n- Test class(es) are properly deployed", s.testClassPerimeter())
	}
	return nil
}

// reducePerimeterFromBaseline removes the test classes that do not compile
// and, when coverage is known for each test, those that cover no line of
// the class.  It ends the spinner of the baseline run.
func (s *MutationTestingService) reducePerimeterFromBaseline(baseline *Baseline, testMethodsPerLine *LineTests) ([]string, error) {
	compileSkips := s.toCompileSkips(baseline.CompileFailures)
	compileSentences := FormatSkippedTestClasses(compileSkips, s.messages)
	compiling := ReducePerimeter(s.apexTestClassNames, compileSkips)
	if len(compiling) == 0 {
		s.spinner.Stop()
		s.announceSkips(compileSentences)
		return nil, &NamedError{Name: "NoUsableTestClassError", Message: s.messages.Get("error.noUsableTestClass", s.apexClassName, strings.Join(compileSentences, "\n"))}
	}
	if baseline.Fidelity == FidelityAggregate {
		s.spinner.Stop("Original tests passed (" + s.messages.Get("info.aggregatedCoverageOnly") + ")")
	} else {
		s.spinner.Stop("Original tests passed")
	}
	s.announceSkips(compileSentences)

	var silent []SkippedTestClass
	if baseline.Fidelity == FidelityPerTest {
		contributing := map[string]bool{}
		for _, line := range testMethodsPerLine.Lines() {
			for _, id := range testMethodsPerLine.Get(line).IDs() {
				contributing[strings.ToLower(TestClassOf(id))] = true
			}
		}
		for _, name := range compiling {
			if !contributing[strings.ToLower(name)] {
				silent = append(silent, SkippedTestClass{ClassName: name, Reason: ReasonNoCoverage})
			}
		}
		silent = AttachSuiteProvenance(silent, s.testClassOrigins)
	}
	s.announceSkips(FormatSkippedTestClasses(silent, s.messages))
	return ReducePerimeter(compiling, silent), nil
}

func (s *MutationTestingService) toCompileSkips(failures []BaselineCompileFailure) []SkippedTestClass {
	details := map[string]string{}
	for _, failure := range failures {
		details[strings.ToLower(failure.ClassName)] = failure.Message
	}
	var skips []SkippedTestClass
	for _, name := range s.apexTestClassNames {
		if detail, ok := details[strings.ToLower(name)]; ok {
			skips = append(skips, SkippedTestClass{ClassName: name, Reason: ReasonDoesNotCompile, Detail: detail})
		}
	}
	return AttachSuiteProvenance(skips, s.testClassOrigins)
}

func (s *MutationTestingService) announceSkips(sentences []string) {
	for _, sentence := range sentences {
		s.spinner.Start(sentence)
		s.spinner.Stop()
	}
}

func (s *MutationTestingService) generateMutations(apexClass ApexClass, coveredLines map[int]bool, registry *apextype.Registry, parsed *mutator.Parsed) (*MutantGenerator, []*mutator.Mutation, error) {
	s.spinner.Start(fmt.Sprintf(`Generating mutants for "%s" ApexClass`, s.apexClassName))
	generator := &MutantGenerator{Warn: s.Warn}
	var filter *MutatorFilter
	switch {
	case s.includeMutators != nil:
		filter = &MutatorFilter{Include: s.includeMutators}
	case s.excludeMutators != nil:
		filter = &MutatorFilter{Exclude: s.excludeMutators}
	}
	mutations, _, err := generator.Compute(apexClass.Body, coveredLines, registry, filter, s.skipPatterns, s.allowedLines, parsed)
	if err != nil {
		return nil, nil, err
	}
	if len(mutations) == 0 {
		s.spinner.Stop("0 mutations generated")
		return nil, nil, errors.New(s.messages.Get("error.noMutations", s.apexClassName, len(coveredLines)))
	}
	s.spinner.Stop(strconv.Itoa(len(mutations)) + " mutations generated")
	return generator, mutations, nil
}

// displayTimeEstimate prints the time the run is expected to take: the
// times of one deployment and one test run of the baseline, for each
// group.
func (s *MutationTestingService) displayTimeEstimate(deployMs, testMs float64, mutationCount, groupCount int) {
	s.spinner.Start(s.messages.Get("info.timeEstimate", FormatDuration((deployMs+testMs)*float64(groupCount))))
	s.spinner.Stop(s.messages.Get("info.timeEstimateBreakdown", FormatDuration(deployMs), FormatDuration(testMs), mutationCount, groupCount))
}

func mutantID(apexClassName string, mutation *mutator.Mutation) string {
	start := mutation.Start
	return fmt.Sprintf("%s-%d-%d-%d-%d", apexClassName, start.GetLine(), start.GetColumn(), start.GetTokenIndex(), now().UnixMilli())
}

func (s *MutationTestingService) buildDryRunResult(apexClass ApexClass, mutations []*mutator.Mutation, retained []string) (*Result, error) {
	result := &Result{SourceFile: s.apexClassName, SourceFileContent: apexClass.Body, TestFiles: retained, Mutants: []Mutant{}}
	for _, mutation := range mutations {
		location, err := MutationPosition(mutation)
		if err != nil {
			return nil, err
		}
		original, err := MutationOriginalText(mutation, s.apexClassContent)
		if err != nil {
			return nil, err
		}
		result.Mutants = append(result.Mutants, Mutant{
			ID:          mutantID(s.apexClassName, mutation),
			MutatorName: mutation.Name,
			Status:      StatusPending,
			Location:    location,
			Replacement: mutation.Replacement,
			Original:    original,
		})
	}
	return result, nil
}

func (s *MutationTestingService) executeMutationLoop(apexClass ApexClass, mutations []*mutator.Mutation, groups []MutationGroup, generator *MutantGenerator, parsed *mutator.Parsed, testMethodsPerLine *LineTests, retained []string) (*Result, error) {
	s.progress.Start(len(mutations), "Starting mutation testing")
	executor := &GroupExecutor{
		apexClassName:      s.apexClassName,
		apexClassContent:   s.apexClassContent,
		tokens:             parsed.Tokens,
		testMethodsPerLine: testMethodsPerLine,
		generator:          generator,
		testBed:            s.engine.TestBed,
		progress:           s.progress,
		messages:           s.messages,
	}
	indexOf := make(map[*mutator.Mutation]int, len(mutations))
	for index, mutation := range mutations {
		indexOf[mutation] = index
	}
	// The results are returned in the order of the mutations, whatever
	// the order of the groups.
	ordered := make([]*Mutant, len(mutations))
	completed := 0
	loopStart := now()
	for _, group := range groups {
		results, err := executor.Evaluate(group, completed, loopStart, len(mutations))
		if err != nil {
			return nil, err
		}
		for index, mutation := range group.Mutations {
			if index < len(results) {
				result := results[index]
				ordered[indexOf[mutation]] = &result
			}
		}
		completed += len(group.Mutations)
	}
	s.progress.Finish("All mutations evaluated")
	result := &Result{SourceFile: s.apexClassName, SourceFileContent: apexClass.Body, TestFiles: retained, Mutants: []Mutant{}}
	for _, mutant := range ordered {
		if mutant != nil {
			result.Mutants = append(result.Mutants, *mutant)
		}
	}
	return result, nil
}

func (s *MutationTestingService) rollback(policy RestorePolicy) error {
	s.spinner.Start(fmt.Sprintf(`Rolling back "%s" ApexClass to its original state`, s.apexClassName))
	if err := s.engine.TestBed.Restore(policy); err != nil {
		s.spinner.Stop(fmt.Sprintf("Rollback FAILED — '%s' remains in a mutated state on the target org. Redeploy the original class manually.", s.apexClassName))
		return fmt.Errorf("Rollback of '%s' failed. Underlying cause: %s. The class on the target org is still in a mutated state. Redeploy manually.", s.apexClassName, RenderOrgDetail(err.Error()))
	}
	s.spinner.Stop("Done")
	return nil
}
