package service

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/messages"
)

// Transcribed from test/unit/service/testSuiteResolver.test.ts and
// test/unit/service/apexClassValidator.test.ts.  Upstream's cases of
// ApexClassValidator.assessPerimeter have no counterpart: the Go code
// calls SourceProvider.AssessPerimeter without a wrapper.

// perimeterSource is a SourceProvider that returns fixed values and
// records the arguments of each call.
type perimeterSource struct {
	classExists    bool
	classExistsErr error
	members        []TestSuiteMember
	membersErr     error
	existingSuites []string
	existingErr    error

	classExistsCalls    []string
	membersCalls        [][]string
	existingSuitesCalls [][]string
}

func (s *perimeterSource) ClassExists(name string) (bool, error) {
	s.classExistsCalls = append(s.classExistsCalls, name)
	return s.classExists, s.classExistsErr
}

func (s *perimeterSource) ReadClass(string) (ApexClass, error) { return ApexClass{}, nil }

func (s *perimeterSource) ListDependencies(ApexClass) (TypeDependencies, error) {
	return TypeDependencies{}, nil
}

func (s *perimeterSource) AssessPerimeter([]string) ([]SkippedTestClass, error) { return nil, nil }

func (s *perimeterSource) ReadTestSuiteMembers(suiteNames []string) ([]TestSuiteMember, error) {
	s.membersCalls = append(s.membersCalls, suiteNames)
	return s.members, s.membersErr
}

func (s *perimeterSource) ReadExistingTestSuiteNames(suiteNames []string) ([]string, error) {
	s.existingSuitesCalls = append(s.existingSuitesCalls, suiteNames)
	return s.existingSuites, s.existingErr
}

func TestValidateClass(t *testing.T) {
	parameter := Parameter{
		ApexClassName:      "TestClass",
		ApexTestClassNames: []string{"TestClassTest"},
		ReportDir:          "reports",
	}

	t.Run("a class that does not exist is an ApexClassNotFoundError with the class name", func(t *testing.T) {
		source := &perimeterSource{classExists: false}

		err := ValidateClass(source, parameter)

		var notFound *ApexClassNotFoundError
		if !errors.As(err, &notFound) {
			t.Fatalf("error = %v, want an *ApexClassNotFoundError", err)
		}
		if notFound.ClassName != "TestClass" {
			t.Errorf("class name = %q, want %q", notFound.ClassName, "TestClass")
		}
		if want := "Apex class 'TestClass' not found"; err.Error() != want {
			t.Errorf("error = %q, want %q", err, want)
		}
	})

	t.Run("a class that exists is checked once and gives no error", func(t *testing.T) {
		source := &perimeterSource{classExists: true}

		err := ValidateClass(source, parameter)

		if err != nil {
			t.Errorf("error = %v, want none", err)
		}
		if !reflect.DeepEqual(source.classExistsCalls, []string{"TestClass"}) {
			t.Errorf("ClassExists calls = %v, want [TestClass]", source.classExistsCalls)
		}
	})

	t.Run("an error of the source is returned unchanged", func(t *testing.T) {
		failure := errors.New("org unavailable")
		source := &perimeterSource{classExistsErr: failure}

		if err := ValidateClass(source, parameter); err != failure {
			t.Errorf("error = %v, want %v", err, failure)
		}
	})
}

func TestTestSuiteResolverResolve(t *testing.T) {
	suiteParameter := func(testClasses []string, suites ...string) Parameter {
		return Parameter{
			ApexClassName:      "MyClass",
			ApexTestClassNames: testClasses,
			ApexTestSuiteNames: suites,
			ReportDir:          "reports",
		}
	}
	member := func(suiteName, className string) TestSuiteMember {
		return TestSuiteMember{SuiteName: suiteName, ClassName: className}
	}

	t.Run("without suite names the parameter is returned unchanged and the source is not read", func(t *testing.T) {
		for _, suites := range [][]string{nil, {}} {
			source := &perimeterSource{}
			parameter := suiteParameter([]string{"MyClassTest"}, suites...)

			result, err := NewTestSuiteResolver(source, messages.Load()).Resolve(parameter)

			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(result, parameter) {
				t.Errorf("result = %+v, want %+v", result, parameter)
			}
			if result.TestClassOrigins != nil {
				t.Errorf("origins = %v, want nil", result.TestClassOrigins)
			}
			if len(source.membersCalls) != 0 {
				t.Errorf("ReadTestSuiteMembers calls = %v, want none", source.membersCalls)
			}
		}
	})

	successes := []struct {
		name        string
		parameter   Parameter
		members     []TestSuiteMember
		wantClasses []string
		// wantOrigins is not compared when it is nil.
		wantOrigins map[string][]string
	}{
		{
			name:      "the members of one suite are the test classes, in the order the source returns them",
			parameter: suiteParameter([]string{}, "Alpha"),
			members: []TestSuiteMember{
				member("Alpha", "AlphaTestA"),
				member("Alpha", "AlphaTestB"),
				member("Alpha", "AlphaTestC"),
			},
			wantClasses: []string{"AlphaTestA", "AlphaTestB", "AlphaTestC"},
			wantOrigins: map[string][]string{
				"alphatesta": {"Alpha"},
				"alphatestb": {"Alpha"},
				"alphatestc": {"Alpha"},
			},
		},
		{
			name:        "the members of two suites are in the order the suites were named",
			parameter:   suiteParameter([]string{}, "Zed", "Alpha"),
			members:     []TestSuiteMember{member("Alpha", "AlphaTest"), member("Zed", "ZedTest")},
			wantClasses: []string{"ZedTest", "AlphaTest"},
		},
		{
			name:        "a class of two suites lists the suites in the order they were named",
			parameter:   suiteParameter([]string{}, "Zed", "Alpha"),
			members:     []TestSuiteMember{member("Alpha", "SharedTest"), member("Zed", "SharedTest")},
			wantClasses: []string{"SharedTest"},
			wantOrigins: map[string][]string{"sharedtest": {"Zed", "Alpha"}},
		},
		{
			name:        "a class of two suites is one test class",
			parameter:   suiteParameter([]string{}, "Alpha", "Beta"),
			members:     []TestSuiteMember{member("Alpha", "SharedTest"), member("Beta", "SharedTest")},
			wantClasses: []string{"SharedTest"},
			wantOrigins: map[string][]string{"sharedtest": {"Alpha", "Beta"}},
		},
		{
			name:        "a suite member also named as a test class in another case keeps the spelling given and has no origin",
			parameter:   suiteParameter([]string{"sHAREDtest"}, "Alpha"),
			members:     []TestSuiteMember{member("Alpha", "SharedTest")},
			wantClasses: []string{"sHAREDtest"},
			wantOrigins: map[string][]string{},
		},
		{
			name:        "the same class in two suites in different case has one origin entry with both suites",
			parameter:   suiteParameter([]string{}, "Alpha", "Beta"),
			members:     []TestSuiteMember{member("Alpha", "BarTest"), member("Beta", "bartest")},
			wantClasses: []string{"BarTest"},
			wantOrigins: map[string][]string{"bartest": {"Alpha", "Beta"}},
		},
		{
			name:        "the origin keeps the case of the suite name and has the class name in lower case",
			parameter:   suiteParameter([]string{}, "MySuite"),
			members:     []TestSuiteMember{member("MySuite", "AlphaTest")},
			wantClasses: []string{"AlphaTest"},
			wantOrigins: map[string][]string{"alphatest": {"MySuite"}},
		},
		{
			name:        "the test classes given come before the suite members",
			parameter:   suiteParameter([]string{"CliTest"}, "Alpha"),
			members:     []TestSuiteMember{member("Alpha", "AlphaTest")},
			wantClasses: []string{"CliTest", "AlphaTest"},
		},
		{
			name:      "suite names that differ only in case each contribute their own members",
			parameter: suiteParameter([]string{}, "Foo", "foo"),
			members: []TestSuiteMember{
				member("foo", "AlphaTest"),
				member("Foo", "SharedTest"),
				member("foo", "SharedTest"),
				member("Foo", "ZedTest"),
			},
			wantClasses: []string{"SharedTest", "ZedTest", "AlphaTest"},
		},
	}
	for _, c := range successes {
		t.Run(c.name, func(t *testing.T) {
			source := &perimeterSource{members: c.members}
			givenClasses := append([]string{}, c.parameter.ApexTestClassNames...)

			result, err := NewTestSuiteResolver(source, messages.Load()).Resolve(c.parameter)

			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(result.ApexTestClassNames, c.wantClasses) {
				t.Errorf("test classes = %v, want %v", result.ApexTestClassNames, c.wantClasses)
			}
			if c.wantOrigins != nil && !reflect.DeepEqual(result.TestClassOrigins, c.wantOrigins) {
				t.Errorf("origins = %v, want %v", result.TestClassOrigins, c.wantOrigins)
			}
			if !reflect.DeepEqual(c.parameter.ApexTestClassNames, givenClasses) {
				t.Errorf("test classes of the input = %v, want %v", c.parameter.ApexTestClassNames, givenClasses)
			}
			if want := [][]string{c.parameter.ApexTestSuiteNames}; !reflect.DeepEqual(source.membersCalls, want) {
				t.Errorf("ReadTestSuiteMembers calls = %v, want %v", source.membersCalls, want)
			}
			if len(source.existingSuitesCalls) != 0 {
				t.Errorf("ReadExistingTestSuiteNames calls = %v, want none", source.existingSuitesCalls)
			}
		})
	}

	t.Run("the other options are returned unchanged", func(t *testing.T) {
		parameter := suiteParameter([]string{"MyClassTest"}, "Alpha")
		parameter.DryRun = true
		parameter.Threshold = floatPointer(80)
		source := &perimeterSource{members: []TestSuiteMember{member("Alpha", "AlphaTest")}}

		result, err := NewTestSuiteResolver(source, messages.Load()).Resolve(parameter)

		if err != nil {
			t.Fatal(err)
		}
		want := parameter
		want.ApexTestClassNames = []string{"MyClassTest", "AlphaTest"}
		want.TestClassOrigins = map[string][]string{"alphatest": {"Alpha"}}
		if !reflect.DeepEqual(result, want) {
			t.Errorf("result = %+v, want %+v", result, want)
		}
	})

	failures := []struct {
		name           string
		parameter      Parameter
		members        []TestSuiteMember
		existingSuites []string
		// wantLines are the message key and the suite name of each line
		// of the error.
		wantLines    [][2]string
		wantExisting []string
	}{
		{
			name:         "a suite whose only match differs in case is not found",
			parameter:    suiteParameter([]string{}, "Alpha", "alpha"),
			members:      []TestSuiteMember{member("Alpha", "AlphaTest")},
			wantLines:    [][2]string{{"error.testSuiteNotFound", "alpha"}},
			wantExisting: []string{"alpha"},
		},
		{
			name:         "a suite that does not exist is not found",
			parameter:    suiteParameter([]string{"MyClassTest"}, "Nope"),
			wantLines:    [][2]string{{"error.testSuiteNotFound", "Nope"}},
			wantExisting: []string{"Nope"},
		},
		{
			name:           "a suite that exists and has no member is empty",
			parameter:      suiteParameter([]string{"MyClassTest"}, "Empty"),
			existingSuites: []string{"Empty"},
			wantLines:      [][2]string{{"error.testSuiteEmpty", "Empty"}},
			wantExisting:   []string{"Empty"},
		},
		{
			name:         "a suite name in the wrong case is not found",
			parameter:    suiteParameter([]string{"MyClassTest"}, "alpha"),
			wantLines:    [][2]string{{"error.testSuiteNotFound", "alpha"}},
			wantExisting: []string{"alpha"},
		},
		{
			name:         "of two suites only the one without members is checked for existence",
			parameter:    suiteParameter([]string{"MyClassTest"}, "Alpha", "Nope"),
			members:      []TestSuiteMember{member("Alpha", "AlphaTest")},
			wantLines:    [][2]string{{"error.testSuiteNotFound", "Nope"}},
			wantExisting: []string{"Nope"},
		},
		{
			name:           "an empty suite and a missing suite give one existence check and two lines",
			parameter:      suiteParameter([]string{"MyClassTest"}, "Alpha", "Empty", "Nope"),
			members:        []TestSuiteMember{member("Alpha", "AlphaTest")},
			existingSuites: []string{"Empty"},
			wantLines:      [][2]string{{"error.testSuiteEmpty", "Empty"}, {"error.testSuiteNotFound", "Nope"}},
			wantExisting:   []string{"Empty", "Nope"},
		},
	}
	for _, c := range failures {
		t.Run(c.name, func(t *testing.T) {
			source := &perimeterSource{members: c.members, existingSuites: c.existingSuites}

			_, err := NewTestSuiteResolver(source, messages.Load()).Resolve(c.parameter)

			if err == nil {
				t.Fatal("no error")
			}
			var lines []string
			for _, line := range c.wantLines {
				lines = append(lines, messages.Load().Get(line[0], line[1]))
			}
			if want := strings.Join(lines, "\n"); err.Error() != want {
				t.Errorf("error = %q, want %q", err, want)
			}
			if want := [][]string{c.parameter.ApexTestSuiteNames}; !reflect.DeepEqual(source.membersCalls, want) {
				t.Errorf("ReadTestSuiteMembers calls = %v, want %v", source.membersCalls, want)
			}
			if want := [][]string{c.wantExisting}; !reflect.DeepEqual(source.existingSuitesCalls, want) {
				t.Errorf("ReadExistingTestSuiteNames calls = %v, want %v", source.existingSuitesCalls, want)
			}
		})
	}

	t.Run("the texts for a missing suite and an empty suite start as upstream's do", func(t *testing.T) {
		source := &perimeterSource{
			members:        []TestSuiteMember{member("Alpha", "AlphaTest")},
			existingSuites: []string{"Empty"},
		}

		_, err := NewTestSuiteResolver(source, messages.Load()).Resolve(suiteParameter(nil, "Alpha", "Empty", "Nope"))

		if err == nil {
			t.Fatal("no error")
		}
		lines := strings.Split(err.Error(), "\n")
		if len(lines) != 2 {
			t.Fatalf("error has %d lines, want 2: %q", len(lines), err)
		}
		if prefix := "Apex test suite 'Empty' contains no Apex test classes"; !strings.HasPrefix(lines[0], prefix) {
			t.Errorf("line 1 = %q, want prefix %q", lines[0], prefix)
		}
		if prefix := "Apex test suite 'Nope' not found"; !strings.HasPrefix(lines[1], prefix) {
			t.Errorf("line 2 = %q, want prefix %q", lines[1], prefix)
		}
	})

	t.Run("an error reading the suite members is returned unchanged", func(t *testing.T) {
		failure := errors.New("org unavailable")
		source := &perimeterSource{membersErr: failure}

		_, err := NewTestSuiteResolver(source, messages.Load()).Resolve(suiteParameter(nil, "Alpha"))

		if err != failure {
			t.Errorf("error = %v, want %v", err, failure)
		}
	})

	t.Run("an error reading the existing suite names is returned unchanged", func(t *testing.T) {
		failure := errors.New("org unavailable")
		source := &perimeterSource{existingErr: failure}

		_, err := NewTestSuiteResolver(source, messages.Load()).Resolve(suiteParameter(nil, "Alpha"))

		if err != failure {
			t.Errorf("error = %v, want %v", err, failure)
		}
	})
}
