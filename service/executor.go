package service

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/antlr4-go/antlr/v4"

	"github.com/ForceCLI/apex-mutation-testing-plugin/messages"
	"github.com/ForceCLI/apex-mutation-testing-plugin/mutator"
)

const passOutcome = "Pass"

// GroupExecutor evaluates one group of mutations: it deploys the class
// with the mutations applied, runs the tests that cover them, and decides
// for each mutant whether a test killed it.
type GroupExecutor struct {
	apexClassName      string
	apexClassContent   string
	tokens             *antlr.CommonTokenStream
	testMethodsPerLine *LineTests
	generator          *MutantGenerator
	testBed            TestBed
	progress           Progress
	messages           *messages.Messages
}

// groupOutcome is the verdict of the test bed or the error it returned.
type groupOutcome struct {
	verdict Verdict
	err     error
}

// Evaluate returns the outcome of each mutation of the group, in the
// order of the group.
func (e *GroupExecutor) Evaluate(group MutationGroup, completedSoFar int, loopStart time.Time, totalMutations int) ([]Mutant, error) {
	e.announceGroup(group, FormatRemainingTime(loopStart, completedSoFar, totalMutations), completedSoFar)
	results, progressMessage, err := e.evaluateGroup(group, completedSoFar)
	if err != nil {
		return nil, err
	}
	completed := completedSoFar + len(group.Mutations)
	e.progress.Update(completed, FormatRemainingTime(loopStart, completed, totalMutations)+progressMessage)
	return results, nil
}

func (e *GroupExecutor) announceGroup(group MutationGroup, remaining string, completedSoFar int) {
	if len(group.Mutations) == 1 {
		mutation := group.Mutations[0]
		line := mutation.Start.GetLine()
		e.progress.Update(completedSoFar, fmt.Sprintf(`%sDeploying "%s" mutation at line %d`, remaining, mutation.Replacement, line))
		if tests := e.testMethodsPerLine.Get(line); tests != nil {
			e.progress.Update(completedSoFar, fmt.Sprintf(`%sRunning %d tests methods for "%s" mutation at line %d`, remaining, tests.Len(), mutation.Replacement, line))
		}
		return
	}
	lines := make([]int, len(group.Mutations))
	for index, mutation := range group.Mutations {
		lines[index] = mutation.Start.GetLine()
	}
	sort.Ints(lines)
	texts := make([]string, len(lines))
	for index, line := range lines {
		texts[index] = strconv.Itoa(line)
	}
	e.progress.Update(completedSoFar, fmt.Sprintf("%sEvaluating %d mutations on lines %s", remaining, len(group.Mutations), strings.Join(texts, ", ")))
}

func (e *GroupExecutor) evaluateGroup(group MutationGroup, completedSoFar int) ([]Mutant, string, error) {
	mutated, err := e.generator.MutateMany(group.Mutations, e.tokens)
	if err != nil {
		return nil, "", err
	}
	var outcome groupOutcome
	outcome.verdict, outcome.err = e.testBed.Evaluate(mutated, group.TestMethods)

	// A group that did not deploy, did not run, or did not report every
	// expected test is evaluated again one mutation at a time.
	if len(group.Mutations) > 1 && (outcome.err != nil || outcome.verdict.NotCompilable || hasCoverageGap(outcome.verdict.Result, group.TestMethods)) {
		return e.evaluateOneByOne(group, completedSoFar)
	}
	mutation := group.Mutations[0]
	if outcome.err != nil {
		message := outcome.err.Error()
		result, err := e.buildMutantResult(mutation, StatusRuntimeError, message, nil)
		if err != nil {
			return nil, "", err
		}
		return []Mutant{result}, "Mutation result: runtime error (" + message + ")", nil
	}
	if outcome.verdict.NotCompilable {
		result, err := e.buildMutantResult(mutation, StatusCompileError, outcome.verdict.Detail, nil)
		if err != nil {
			return nil, "", err
		}
		return []Mutant{result}, fmt.Sprintf("Mutation result: compile error at line %d", mutation.Start.GetLine()), nil
	}
	results, err := e.attributeOutcomes(group, outcome.verdict.Result)
	if err != nil {
		return nil, "", err
	}
	return results, groupProgressMessage(results), nil
}

func (e *GroupExecutor) evaluateOneByOne(group MutationGroup, completedSoFar int) ([]Mutant, string, error) {
	e.progress.Update(completedSoFar, e.messages.Get("info.groupingFallback", len(group.Mutations)))
	var results []Mutant
	for _, mutation := range group.Mutations {
		single := MutationGroup{
			Mutations:   []*mutator.Mutation{mutation},
			TestMethods: e.testMethodsPerLine.Get(mutation.Start.GetLine()),
		}
		singleResults, _, err := e.evaluateGroup(single, completedSoFar)
		if err != nil {
			return nil, "", err
		}
		results = append(results, singleResults...)
	}
	return results, fmt.Sprintf("Fallback for group of %d complete", len(group.Mutations)), nil
}

func (e *GroupExecutor) attributeOutcomes(group MutationGroup, testResult *TestRunResult) ([]Mutant, error) {
	outcomes := map[string]string{}
	runPassed := false
	if testResult != nil {
		for _, test := range testResult.Tests {
			outcomes[QualifyTestMethod(test.ClassName, test.MethodName)] = test.Outcome
		}
		runPassed = testResult.Outcome == "Passed"
	}
	results := make([]Mutant, len(group.Mutations))
	for index, mutation := range group.Mutations {
		result, err := e.attribute(mutation, outcomes, runPassed)
		if err != nil {
			return nil, err
		}
		results[index] = result
	}
	return results, nil
}

// attribute decides whether the tests that cover the line of a mutation
// killed it.  The run stops at the first failing test, so some of them may
// have no outcome; then the mutant counts as killed when the run as a
// whole did not pass.
func (e *GroupExecutor) attribute(mutation *mutator.Mutation, outcomes map[string]string, runPassed bool) (Mutant, error) {
	tests := e.testMethodsPerLine.Get(mutation.Start.GetLine())
	if tests.Len() == 0 {
		status := StatusKilled
		if runPassed {
			status = StatusSurvived
		}
		return e.buildMutantResult(mutation, status, "", nil)
	}
	coveredBy := tests.Sorted()
	killedBy := []string{}
	completed := 0
	for _, id := range coveredBy {
		outcome, ok := outcomes[id]
		if !ok {
			continue
		}
		completed++
		if outcome != passOutcome {
			killedBy = append(killedBy, id)
		}
	}
	status := StatusSurvived
	if len(killedBy) > 0 || (completed < len(coveredBy) && !runPassed) {
		status = StatusKilled
	}
	return e.buildMutantResult(mutation, status, "", &Attribution{CoveredBy: coveredBy, KilledBy: killedBy, TestsCompleted: completed})
}

// hasCoverageGap reports whether the run lacks the outcome of an expected
// test.
func hasCoverageGap(testResult *TestRunResult, expected *TestSet) bool {
	reported := map[string]bool{}
	if testResult != nil {
		for _, test := range testResult.Tests {
			reported[QualifyTestMethod(test.ClassName, test.MethodName)] = true
		}
	}
	for _, id := range expected.IDs() {
		if !reported[id] {
			return true
		}
	}
	return false
}

func groupProgressMessage(results []Mutant) string {
	if len(results) == 1 {
		if results[0].Status == StatusSurvived {
			return "Mutation result: zombie"
		}
		return "Mutation result: mutant killed"
	}
	killed := 0
	for _, result := range results {
		if result.Status == StatusKilled {
			killed++
		}
	}
	return fmt.Sprintf("Group of %d evaluated: %d killed, %d survived", len(results), killed, len(results)-killed)
}

func (e *GroupExecutor) buildMutantResult(mutation *mutator.Mutation, status, statusReason string, attribution *Attribution) (Mutant, error) {
	location, err := MutationPosition(mutation)
	if err != nil {
		return Mutant{}, err
	}
	original, err := MutationOriginalText(mutation, e.apexClassContent)
	if err != nil {
		return Mutant{}, err
	}
	return Mutant{
		ID:           mutantID(e.apexClassName, mutation),
		MutatorName:  mutation.Name,
		Status:       status,
		StatusReason: statusReason,
		Attribution:  attribution,
		Location:     location,
		Replacement:  mutation.Replacement,
		Original:     original,
	}, nil
}
