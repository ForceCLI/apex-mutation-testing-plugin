package service

import (
	"errors"
	"fmt"
	"strings"

	"github.com/ForceCLI/apex-mutation-testing-plugin/messages"
)

// ApexClassNotFoundError reports that the class to mutate is not in the
// org.
type ApexClassNotFoundError struct {
	ClassName string
}

func (e *ApexClassNotFoundError) Error() string {
	return fmt.Sprintf("Apex class '%s' not found", e.ClassName)
}

// ValidateClass checks that the class to mutate exists.
func ValidateClass(source SourceProvider, parameter Parameter) error {
	exists, err := source.ClassExists(parameter.ApexClassName)
	if err != nil {
		return err
	}
	if !exists {
		return &ApexClassNotFoundError{ClassName: parameter.ApexClassName}
	}
	return nil
}

// TestSuiteResolver adds the classes of the test suites to the test
// classes of a run.
type TestSuiteResolver struct {
	source   SourceProvider
	messages *messages.Messages
}

func NewTestSuiteResolver(source SourceProvider, m *messages.Messages) *TestSuiteResolver {
	return &TestSuiteResolver{source: source, messages: m}
}

// Resolve returns the parameter with the members of each suite appended
// to the test classes, suite by suite in the order the suites were named,
// and records which suites contributed each class.  A suite that does not
// exist or has no class is an error.
func (r *TestSuiteResolver) Resolve(parameter Parameter) (Parameter, error) {
	suiteNames := parameter.ApexTestSuiteNames
	if len(suiteNames) == 0 {
		return parameter, nil
	}
	members, err := r.source.ReadTestSuiteMembers(suiteNames)
	if err != nil {
		return Parameter{}, err
	}
	resolvedSuites := map[string]bool{}
	for _, member := range members {
		resolvedSuites[member.SuiteName] = true
	}
	var unresolved []string
	for _, name := range suiteNames {
		if !resolvedSuites[name] {
			unresolved = append(unresolved, name)
		}
	}
	if len(unresolved) > 0 {
		return Parameter{}, r.unresolvedSuitesError(unresolved)
	}

	typed := map[string]bool{}
	for _, name := range parameter.ApexTestClassNames {
		typed[strings.ToLower(name)] = true
	}
	origins := map[string][]string{}
	names := append([]string{}, parameter.ApexTestClassNames...)
	for _, suiteName := range suiteNames {
		for _, member := range members {
			if member.SuiteName != suiteName {
				continue
			}
			names = append(names, member.ClassName)
			if key := strings.ToLower(member.ClassName); !typed[key] {
				origins[key] = append(origins[key], suiteName)
			}
		}
	}
	perimeter, err := NormalizeClassPerimeter(names, r.messages)
	if err != nil {
		return Parameter{}, err
	}
	resolved := parameter
	resolved.ApexTestClassNames = perimeter
	resolved.TestClassOrigins = origins
	return resolved, nil
}

func (r *TestSuiteResolver) unresolvedSuitesError(suiteNames []string) error {
	existing, err := r.source.ReadExistingTestSuiteNames(suiteNames)
	if err != nil {
		return err
	}
	exists := map[string]bool{}
	for _, name := range existing {
		exists[name] = true
	}
	lines := make([]string, len(suiteNames))
	for index, name := range suiteNames {
		if exists[name] {
			lines[index] = r.messages.Get("error.testSuiteEmpty", name)
		} else {
			lines[index] = r.messages.Get("error.testSuiteNotFound", name)
		}
	}
	return errors.New(strings.Join(lines, "\n"))
}
