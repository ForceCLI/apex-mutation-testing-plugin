package service

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// CoverageStrategy reads from a test run which tests cover each line of
// the class under test.
type CoverageStrategy interface {
	// Fidelity is FidelityPerTest or FidelityAggregate.
	Fidelity() string
	TestMethodsPerLine(result *TestRunResult) *LineTests
}

// PerTestCoverageStrategy uses the coverage the org records for each test
// method.
type PerTestCoverageStrategy struct {
	targetClassLower string
}

func NewPerTestCoverageStrategy(apexClassName string) *PerTestCoverageStrategy {
	return &PerTestCoverageStrategy{targetClassLower: strings.ToLower(apexClassName)}
}

func (s *PerTestCoverageStrategy) Fidelity() string { return FidelityPerTest }

func (s *PerTestCoverageStrategy) TestMethodsPerLine(result *TestRunResult) *LineTests {
	perLine := NewLineTests()
	for _, test := range result.Tests {
		for _, coverage := range test.Coverage {
			if strings.ToLower(coverage.ClassName) != s.targetClassLower {
				continue
			}
			for _, line := range coverage.CoveredLines {
				perLine.Add(line, QualifyTestMethod(test.ClassName, coverage.TestMethodName))
			}
		}
	}
	return perLine
}

// AggregateCoverageStrategy is used when the org stores only aggregate
// coverage: every test that ran counts as covering every covered line.
type AggregateCoverageStrategy struct {
	targetClassLower string
}

func NewAggregateCoverageStrategy(apexClassName string) *AggregateCoverageStrategy {
	return &AggregateCoverageStrategy{targetClassLower: strings.ToLower(apexClassName)}
}

func (s *AggregateCoverageStrategy) Fidelity() string { return FidelityAggregate }

func (s *AggregateCoverageStrategy) TestMethodsPerLine(result *TestRunResult) *LineTests {
	var ids []string
	for _, test := range result.Tests {
		ids = append(ids, QualifyTestMethod(test.ClassName, test.MethodName))
	}
	perLine := NewLineTests()
	for _, coverage := range result.ClassCoverage {
		if strings.ToLower(coverage.ClassName) != s.targetClassLower {
			continue
		}
		for _, line := range coverage.CoveredLines {
			perLine.Set(line, NewTestSet(ids...))
		}
		break
	}
	return perLine
}

// FormatDuration writes a duration in milliseconds as "~1h 2m 3s",
// "~2m 3s" or "~3s".
func FormatDuration(ms float64) string {
	totalSeconds := int64(math.Floor(ms / 1000))
	seconds := totalSeconds % 60
	totalMinutes := totalSeconds / 60
	minutes := totalMinutes % 60
	hours := totalMinutes / 60
	if hours > 0 {
		return fmt.Sprintf("~%dh %dm %ds", hours, minutes, seconds)
	}
	if minutes > 0 {
		return fmt.Sprintf("~%dm %ds", minutes, seconds)
	}
	return fmt.Sprintf("~%ds", seconds)
}

// now is the clock.  Tests replace it.
var now = time.Now

// FormatRemainingTime estimates the time the remaining mutants take from
// the time the completed ones took.  It is empty before the first mutant
// completes.
func FormatRemainingTime(loopStart time.Time, completed, total int) string {
	if completed == 0 {
		return ""
	}
	elapsed := float64(now().Sub(loopStart)) / float64(time.Millisecond)
	remaining := elapsed / float64(completed) * float64(total-completed)
	return "Remaining: " + FormatDuration(remaining) + " | "
}
