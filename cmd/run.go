package cmd

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/ForceCLI/apex-mutation-testing-plugin/messages"
	"github.com/ForceCLI/apex-mutation-testing-plugin/org"
	"github.com/ForceCLI/apex-mutation-testing-plugin/report"
	"github.com/ForceCLI/apex-mutation-testing-plugin/service"
)

// result is the result of the command.  Score is nil for a dry run.
type result struct {
	Score *float64 `json:"score"`
}

// formatNumber writes a number as JavaScript's String does for the values
// a score takes.
func formatNumber(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func (i *invocation) warn(message string) {
	i.warnings = append(i.warnings, message)
	i.ui.warn(message)
}

func (i *invocation) execute() (any, error) {
	threshold, err := i.checkValues()
	if err != nil {
		return nil, err
	}
	if err := i.checkRelations(); err != nil {
		return nil, err
	}
	if err := i.checkDefaultReportDir(); err != nil {
		return nil, err
	}
	conn, err := connect()
	if err != nil {
		return nil, err
	}
	m := messages.Load()
	apexClassName, _ := i.flags.GetString("apex-class")
	engine := org.NewEngine(conn, apexClassName, func(cause error) {
		i.ui.pause(func() {
			fmt.Fprintln(i.ui.out, m.Get("info.syncTransportFallback", service.RenderOrgDetail(cause.Error())))
		})
	})
	if engine.Close != nil {
		defer engine.Close()
	}
	return i.mutate(engine, threshold, m)
}

func (i *invocation) mutate(engine service.Engine, threshold *float64, m *messages.Messages) (any, error) {
	parameter := service.Parameter{
		ApexTestClassNames: i.values("test-class"),
		ApexTestSuiteNames: i.values("test-suite"),
		IncludeMutators:    i.values("include-mutators"),
		ExcludeMutators:    i.values("exclude-mutators"),
		IncludeTestMethods: i.values("include-test-methods"),
		ExcludeTestMethods: i.values("exclude-test-methods"),
		Threshold:          threshold,
		SkipPatterns:       i.values("skip-patterns"),
		Lines:              i.values("lines"),
	}
	parameter.ApexClassName, _ = i.flags.GetString("apex-class")
	parameter.ReportDir, _ = i.flags.GetString("report-dir")
	parameter.DryRun, _ = i.flags.GetBool("dry-run")
	parameter.ConfigFile, _ = i.flags.GetString("config-file")
	if i.given("mutation-grouping") {
		grouping, _ := i.flags.GetBool("mutation-grouping")
		parameter.MutationGrouping = &grouping
	}

	resolved, err := service.NewConfigReader(m).Resolve(parameter)
	if err != nil {
		return nil, err
	}
	if resolved, err = service.NewTestSuiteResolver(engine.Source, m).Resolve(resolved); err != nil {
		return nil, err
	}
	runningKey := "info.CommandIsRunning"
	if resolved.DryRun {
		runningKey = "info.DryRunCommandIsRunning"
	}
	i.ui.log(m.Get(runningKey, resolved.ApexClassName, strings.Join(resolved.ApexTestClassNames, ", ")))

	usable, err := i.reduceToUsablePerimeter(resolved, engine.Source, m)
	if err != nil {
		return nil, err
	}
	resolved.ApexTestClassNames = usable

	mutationTesting, err := service.NewMutationTestingService(progress{i.ui}, i.ui, engine, resolved, m)
	if err != nil {
		return nil, err
	}
	// Node.js prints a process warning on stderr, also with --json.
	mutationTesting.Warn = func(message string) {
		i.ui.interrupt(func() { fmt.Fprintf(i.ui.errOut, "Warning: %s\n", message) })
	}
	mutationResult, err := mutationTesting.Process()
	if err != nil {
		return nil, err
	}
	if err := report.Generate(mutationResult, resolved.ReportDir); err != nil {
		return nil, err
	}
	i.ui.log(m.Get("info.reportGenerated", resolved.ReportDir))

	var score *float64
	if !resolved.DryRun {
		value := service.CalculateScore(mutationResult)
		score = &value
		i.ui.log(m.Get("info.CommandSuccess", formatNumber(value)))
	}
	if score != nil && resolved.Threshold != nil && *score < *resolved.Threshold {
		return nil, &service.NamedError{Name: "ThresholdNotMetError", Message: m.Get("error.thresholdNotMet", formatNumber(*score), formatNumber(*resolved.Threshold))}
	}
	i.ui.infoLine(m.Get("info.EncourageSponsorship"))
	return result{Score: score}, nil
}

// reduceToUsablePerimeter checks that the class to mutate exists and
// removes the test classes that are not in the org or are in a namespace,
// with a warning for each.
func (i *invocation) reduceToUsablePerimeter(parameter service.Parameter, source service.SourceProvider, m *messages.Messages) ([]string, error) {
	if err := service.ValidateClass(source, parameter); err != nil {
		var notFound *service.ApexClassNotFoundError
		if errors.As(err, &notFound) {
			return nil, &service.NamedError{Name: "ApexClassNotFoundError", Message: m.Get("error.apexClassNotFound", notFound.ClassName)}
		}
		return nil, err
	}
	verdicts, err := source.AssessPerimeter(parameter.ApexTestClassNames)
	if err != nil {
		return nil, err
	}
	skipped := service.AttachSuiteProvenance(verdicts, parameter.TestClassOrigins)
	sentences := service.FormatSkippedTestClasses(skipped, m)
	for _, sentence := range sentences {
		i.warn(sentence)
	}
	usable := service.ReducePerimeter(parameter.ApexTestClassNames, skipped)
	if len(usable) == 0 {
		return nil, &service.NamedError{Name: "NoUsableTestClassError", Message: m.Get("error.noUsableTestClass", parameter.ApexClassName, strings.Join(sentences, "\n"))}
	}
	return usable, nil
}
