package service

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/messages"
)

// Transcribed from test/unit/service/configReader.test.ts,
// test/unit/service/skipPattern.test.ts and
// test/unit/service/skipPatternCharacterization.test.ts.
//
// Upstream replaces readFile with a jest mock.  These tests write the file
// in a temporary working directory.  Upstream's cases in which the mock
// rejects with a value that is not an Error, or in which the skip pattern
// compiler throws a string, have no counterpart: os.ReadFile and
// regexp.Compile return only error values.

func baseParameter() Parameter {
	return Parameter{
		ApexClassName:      "MyClass",
		ApexTestClassNames: []string{"MyClassTest"},
		ReportDir:          "reports",
	}
}

// inConfigDir changes the working directory to a new temporary directory.
// When content is not empty it is written there as .mutation-testing.json.
func inConfigDir(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	if content != "" {
		if err := os.WriteFile(filepath.Join(dir, defaultConfigFile), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func resolveConfig(t *testing.T, content string, parameter Parameter) (Parameter, error) {
	t.Helper()
	inConfigDir(t, content)
	return NewConfigReader(messages.Load()).Resolve(parameter)
}

func mustResolveConfig(t *testing.T, content string, parameter Parameter) Parameter {
	t.Helper()
	resolved, err := resolveConfig(t, content, parameter)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	return resolved
}

func floatPointer(value float64) *float64 { return &value }

func boolPointer(value bool) *bool { return &value }

func TestConfigReaderResolve(t *testing.T) {
	t.Run("without a config file the options that were not given stay unset", func(t *testing.T) {
		result := mustResolveConfig(t, "", baseParameter())

		if result.IncludeMutators != nil || result.ExcludeMutators != nil {
			t.Errorf("mutators include = %v, exclude = %v, want nil", result.IncludeMutators, result.ExcludeMutators)
		}
		if result.IncludeTestMethods != nil || result.ExcludeTestMethods != nil {
			t.Errorf("test methods include = %v, exclude = %v, want nil", result.IncludeTestMethods, result.ExcludeTestMethods)
		}
		if result.Threshold != nil {
			t.Errorf("threshold = %v, want nil", *result.Threshold)
		}
		if result.SkipPatterns != nil || result.Lines != nil || result.MutationGrouping != nil {
			t.Errorf("skip patterns = %v, lines = %v, grouping = %v, want nil", result.SkipPatterns, result.Lines, result.MutationGrouping)
		}
	})

	t.Run("mutators.include of the file is used", func(t *testing.T) {
		result := mustResolveConfig(t, `{"mutators":{"include":["ArithmeticOperator"]}}`, baseParameter())

		if !reflect.DeepEqual(result.IncludeMutators, []string{"ArithmeticOperator"}) {
			t.Errorf("include mutators = %v, want [ArithmeticOperator]", result.IncludeMutators)
		}
	})

	t.Run("testMethods.exclude of the file is used", func(t *testing.T) {
		result := mustResolveConfig(t, `{"testMethods":{"exclude":["slowTest"]}}`, baseParameter())

		if !reflect.DeepEqual(result.ExcludeTestMethods, []string{"slowTest"}) {
			t.Errorf("exclude test methods = %v, want [slowTest]", result.ExcludeTestMethods)
		}
	})

	t.Run("threshold of the file is used", func(t *testing.T) {
		result := mustResolveConfig(t, `{"threshold":80}`, baseParameter())

		if result.Threshold == nil || *result.Threshold != 80 {
			t.Errorf("threshold = %v, want 80", result.Threshold)
		}
	})

	t.Run("mutationGrouping of the file is used", func(t *testing.T) {
		result := mustResolveConfig(t, `{"mutationGrouping":true}`, baseParameter())

		if result.MutationGrouping == nil || !*result.MutationGrouping {
			t.Errorf("mutation grouping = %v, want true", result.MutationGrouping)
		}
	})

	t.Run("mutationGrouping of the command line is used without a file", func(t *testing.T) {
		parameter := baseParameter()
		parameter.MutationGrouping = boolPointer(true)

		result := mustResolveConfig(t, "", parameter)

		if result.MutationGrouping == nil || !*result.MutationGrouping {
			t.Errorf("mutation grouping = %v, want true", result.MutationGrouping)
		}
	})

	t.Run("mutationGrouping of the command line replaces that of the file", func(t *testing.T) {
		parameter := baseParameter()
		parameter.MutationGrouping = boolPointer(true)

		result := mustResolveConfig(t, `{"mutationGrouping":false}`, parameter)

		if result.MutationGrouping == nil || !*result.MutationGrouping {
			t.Errorf("mutation grouping = %v, want true", result.MutationGrouping)
		}
	})

	t.Run("a file that is not JSON is an error", func(t *testing.T) {
		_, err := resolveConfig(t, "{ invalid json }", baseParameter())

		if err == nil {
			t.Fatal("no error")
		}
		if prefix := "Failed to parse config file '.mutation-testing.json': "; !strings.HasPrefix(err.Error(), prefix) {
			t.Errorf("error = %q, want prefix %q", err, prefix)
		}
	})

	t.Run("options of the command line replace those of the file", func(t *testing.T) {
		parameter := baseParameter()
		parameter.IncludeMutators = []string{"FromCLI"}
		parameter.ExcludeTestMethods = []string{"cliExcludeMethod"}
		parameter.Threshold = floatPointer(90)

		result := mustResolveConfig(t, `{"mutators":{"include":["FromFile"]},"testMethods":{"exclude":["fileExcludeMethod"]},"threshold":60}`, parameter)

		if !reflect.DeepEqual(result.IncludeMutators, []string{"FromCLI"}) {
			t.Errorf("include mutators = %v, want [FromCLI]", result.IncludeMutators)
		}
		if !reflect.DeepEqual(result.ExcludeTestMethods, []string{"cliExcludeMethod"}) {
			t.Errorf("exclude test methods = %v, want [cliExcludeMethod]", result.ExcludeTestMethods)
		}
		if result.Threshold == nil || *result.Threshold != 90 {
			t.Errorf("threshold = %v, want 90", result.Threshold)
		}
	})

	t.Run("options of the command line are used without a file", func(t *testing.T) {
		parameter := baseParameter()
		parameter.IncludeMutators = []string{"FromCLI"}
		parameter.Threshold = floatPointer(75)

		result := mustResolveConfig(t, "", parameter)

		if !reflect.DeepEqual(result.IncludeMutators, []string{"FromCLI"}) {
			t.Errorf("include mutators = %v, want [FromCLI]", result.IncludeMutators)
		}
		if result.Threshold == nil || *result.Threshold != 75 {
			t.Errorf("threshold = %v, want 75", result.Threshold)
		}
	})

	t.Run("the file named by ConfigFile is read", func(t *testing.T) {
		dir := inConfigDir(t, `{"threshold":10}`)
		if err := os.Mkdir(filepath.Join(dir, "custom"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "custom", "config.json"), []byte(`{"threshold":50}`), 0o644); err != nil {
			t.Fatal(err)
		}
		parameter := baseParameter()
		parameter.ConfigFile = "custom/config.json"

		result, err := NewConfigReader(messages.Load()).Resolve(parameter)

		if err != nil {
			t.Fatal(err)
		}
		if result.Threshold == nil || *result.Threshold != 50 {
			t.Errorf("threshold = %v, want 50", result.Threshold)
		}
	})

	t.Run("a named file that does not exist sets no option", func(t *testing.T) {
		parameter := baseParameter()
		parameter.ConfigFile = "missing.json"

		result := mustResolveConfig(t, `{"threshold":10}`, parameter)

		if result.Threshold != nil {
			t.Errorf("threshold = %v, want nil", *result.Threshold)
		}
	})

	t.Run("without ConfigFile the file .mutation-testing.json of the working directory is read", func(t *testing.T) {
		result := mustResolveConfig(t, `{"threshold":33}`, baseParameter())

		if result.Threshold == nil || *result.Threshold != 33 {
			t.Errorf("threshold = %v, want 33", result.Threshold)
		}
	})

	// Upstream rejects readFile with EACCES.  A directory in place of the
	// file gives a read error that does not depend on the user running the
	// tests.
	t.Run("a read error other than a missing file is an error", func(t *testing.T) {
		dir := inConfigDir(t, "")
		if err := os.Mkdir(filepath.Join(dir, defaultConfigFile), 0o755); err != nil {
			t.Fatal(err)
		}

		_, err := NewConfigReader(messages.Load()).Resolve(baseParameter())

		if err == nil {
			t.Fatal("no error")
		}
		if prefix := "Failed to parse config file '.mutation-testing.json': "; !strings.HasPrefix(err.Error(), prefix) {
			t.Errorf("error = %q, want prefix %q", err, prefix)
		}
	})

	t.Run("a file key that is not an option has no effect on the test classes", func(t *testing.T) {
		parameter := baseParameter()
		parameter.ApexTestClassNames = []string{"CliClass"}

		result := mustResolveConfig(t, `{"testClass":"FromFileShouldBeIgnored"}`, parameter)

		if !reflect.DeepEqual(result.ApexTestClassNames, []string{"CliClass"}) {
			t.Errorf("test classes = %v, want [CliClass]", result.ApexTestClassNames)
		}
	})

	t.Run("skipPatterns of the file are used", func(t *testing.T) {
		result := mustResolveConfig(t, `{"skipPatterns":["System\\.debug","Logger\\."]}`, baseParameter())

		if want := []string{`System\.debug`, `Logger\.`}; !reflect.DeepEqual(result.SkipPatterns, want) {
			t.Errorf("skip patterns = %v, want %v", result.SkipPatterns, want)
		}
	})

	t.Run("skip patterns of the command line replace those of the file", func(t *testing.T) {
		parameter := baseParameter()
		parameter.SkipPatterns = []string{"FromCLI"}

		result := mustResolveConfig(t, `{"skipPatterns":["FromFile"]}`, parameter)

		if !reflect.DeepEqual(result.SkipPatterns, []string{"FromCLI"}) {
			t.Errorf("skip patterns = %v, want [FromCLI]", result.SkipPatterns)
		}
	})
}

func TestConfigReaderResolveValidation(t *testing.T) {
	withParameter := func(change func(*Parameter)) Parameter {
		parameter := baseParameter()
		change(&parameter)
		return parameter
	}
	cases := []struct {
		name      string
		content   string
		parameter Parameter
		// wantError is a part of the error text.  It is empty when Resolve
		// succeeds.
		wantError string
	}{
		{
			name:      "mutators include and exclude in the file",
			content:   `{"mutators":{"include":["ArithmeticOperator"],"exclude":["Increment"]}}`,
			parameter: baseParameter(),
			wantError: "Cannot specify both includeMutators and excludeMutators",
		},
		{
			name:      "testMethods include and exclude in the file",
			content:   `{"testMethods":{"include":["testA"],"exclude":["testB"]}}`,
			parameter: baseParameter(),
			wantError: "Cannot specify both includeTestMethods and excludeTestMethods",
		},
		{
			name:      "only include mutators",
			parameter: withParameter(func(p *Parameter) { p.IncludeMutators = []string{"ArithmeticOperator"} }),
		},
		{
			name:      "only exclude mutators",
			parameter: withParameter(func(p *Parameter) { p.ExcludeMutators = []string{"Increment"} }),
		},
		{
			name:      "only include test methods",
			parameter: withParameter(func(p *Parameter) { p.IncludeTestMethods = []string{"myTest"} }),
		},
		{
			name:      "only exclude test methods",
			parameter: withParameter(func(p *Parameter) { p.ExcludeTestMethods = []string{"slowTest"} }),
		},
		{
			name:      "threshold below 0 in the file",
			content:   `{"threshold":-1}`,
			parameter: baseParameter(),
			wantError: "Threshold must be between 0 and 100",
		},
		{
			name:      "threshold above 100 in the file",
			content:   `{"threshold":101}`,
			parameter: baseParameter(),
			wantError: "Threshold must be between 0 and 100",
		},
		{
			name:      "threshold of 0",
			parameter: withParameter(func(p *Parameter) { p.Threshold = floatPointer(0) }),
		},
		{
			name:      "threshold of 100",
			parameter: withParameter(func(p *Parameter) { p.Threshold = floatPointer(100) }),
		},
		{
			name:      "no threshold",
			parameter: baseParameter(),
		},
		{
			name:      "a line entry that is not a number",
			content:   `{"lines":["abc"]}`,
			parameter: baseParameter(),
			wantError: "Invalid line range 'abc': must be a number or range (e.g., '10' or '1-10')",
		},
		{
			name:      "a line range whose start is above its end",
			content:   `{"lines":["10-5"]}`,
			parameter: baseParameter(),
			wantError: "Invalid line range '10-5': start must be less than or equal to end",
		},
		{
			name:      "a line entry with characters after the number",
			content:   `{"lines":["123abc"]}`,
			parameter: baseParameter(),
			wantError: "Invalid line range '123abc'",
		},
		{
			name:      "a line entry with characters before the number",
			content:   `{"lines":["abc123"]}`,
			parameter: baseParameter(),
			wantError: "Invalid line range 'abc123'",
		},
		{
			name:      "a line range whose start equals its end",
			content:   `{"lines":["5-5"]}`,
			parameter: baseParameter(),
		},
		{
			name:      "no lines",
			parameter: baseParameter(),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := resolveConfig(t, c.content, c.parameter)

			if c.wantError == "" {
				if err != nil {
					t.Errorf("error = %q, want none", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("no error, want %q", c.wantError)
			}
			if !strings.Contains(err.Error(), c.wantError) {
				t.Errorf("error = %q, want it to contain %q", err, c.wantError)
			}
		})
	}
}

func TestConfigReaderResolveLines(t *testing.T) {
	cases := []struct {
		name      string
		content   string
		parameter Parameter
		want      []string
	}{
		{
			name:      "ranges and a number of the file are used",
			content:   `{"lines":["1-10","25-30","42"]}`,
			parameter: baseParameter(),
			want:      []string{"1-10", "25-30", "42"},
		},
		{
			name:    "lines of the command line replace those of the file",
			content: `{"lines":["1-10"]}`,
			parameter: func() Parameter {
				parameter := baseParameter()
				parameter.Lines = []string{"50-60"}
				return parameter
			}(),
			want: []string{"50-60"},
		},
		{
			name:      "a single number of the file is used",
			content:   `{"lines":["42"]}`,
			parameter: baseParameter(),
			want:      []string{"42"},
		},
		{
			name:      "a single range of the file is used",
			content:   `{"lines":["1-5"]}`,
			parameter: baseParameter(),
			want:      []string{"1-5"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			result := mustResolveConfig(t, c.content, c.parameter)

			if !reflect.DeepEqual(result.Lines, c.want) {
				t.Errorf("lines = %v, want %v", result.Lines, c.want)
			}
		})
	}

	t.Run("a single number resolved from the file parses to that line", func(t *testing.T) {
		result := mustResolveConfig(t, `{"lines":["42"]}`, baseParameter())

		parsed, err := ParseLineRanges(result.Lines)

		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(parsed, map[int]bool{42: true}) {
			t.Errorf("parsed lines = %v, want line 42", parsed)
		}
	})
}

func TestConfigReaderResolveTestClassNames(t *testing.T) {
	blankClass := "Blank apex test class name found: '   '"
	cases := []struct {
		name      string
		names     []string
		want      []string
		wantError string
	}{
		{name: "names are trimmed", names: []string{"  A  ", "B"}, want: []string{"A", "B"}},
		{name: "a blank name is an error that quotes the name as given", names: []string{"A", "   ", "B"}, wantError: blankClass},
		{name: "of names that differ only in case the first is kept", names: []string{"A", "a"}, want: []string{"A"}},
		{name: "the order given is kept", names: []string{"B", "A"}, want: []string{"B", "A"}},
		{name: "a single name is unchanged", names: []string{"MyClassTest"}, want: []string{"MyClassTest"}},
		{name: "a name ending in a backslash is an error", names: []string{`Foo\`}, wantError: `Invalid Apex class name: 'Foo\'`},
		{name: "a name with an underscore and a digit is accepted", names: []string{"Logger_Tests2"}, want: []string{"Logger_Tests2"}},
		{name: "a name of one letter is accepted", names: []string{"A"}, want: []string{"A"}},
		{name: "a name with a namespace is an error", names: []string{"ns.ClassName"}, wantError: "Invalid Apex class name: 'ns.ClassName'"},
		{name: "a name starting with a digit is an error", names: []string{"1Foo"}, wantError: "Invalid Apex class name: '1Foo'"},
		{name: "a name with a quote and a query clause is an error", names: []string{`Foo\' OR Id != null`}, wantError: `Invalid Apex class name: 'Foo\' OR Id != null'`},
		{name: "a name with a line break is an error", names: []string{"Foo\nBar"}, wantError: "Invalid Apex class name"},
		{name: "an invalid name repeated in another case is reported with the first spelling", names: []string{"ns.Foo", "NS.FOO"}, wantError: "Invalid Apex class name: 'ns.Foo'"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			parameter := baseParameter()
			parameter.ApexTestClassNames = c.names

			result, err := resolveConfig(t, "", parameter)

			if c.wantError != "" {
				if err == nil {
					t.Fatalf("no error, want %q", c.wantError)
				}
				if !strings.Contains(err.Error(), c.wantError) {
					t.Errorf("error = %q, want it to contain %q", err, c.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(result.ApexTestClassNames, c.want) {
				t.Errorf("test classes = %v, want %v", result.ApexTestClassNames, c.want)
			}
		})
	}

	t.Run("the blank name error is the message error.blankTestClass", func(t *testing.T) {
		parameter := baseParameter()
		parameter.ApexTestClassNames = []string{"A", "   ", "B"}

		_, err := resolveConfig(t, "", parameter)

		if want := messages.Load().Get("error.blankTestClass", "   "); err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
	})

	t.Run("the invalid name error is the message error.invalidClassName", func(t *testing.T) {
		parameter := baseParameter()
		parameter.ApexTestClassNames = []string{`Foo\`}

		_, err := resolveConfig(t, "", parameter)

		if want := messages.Load().Get("error.invalidClassName", `Foo\`); err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
	})

	t.Run("a class to mutate ending in a backslash is an error", func(t *testing.T) {
		parameter := baseParameter()
		parameter.ApexClassName = `Foo\`

		_, err := resolveConfig(t, "", parameter)

		if want := `Invalid Apex class name: 'Foo\'`; err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want it to contain %q", err, want)
		}
	})
}

func TestConfigReaderResolveTestSuiteNames(t *testing.T) {
	t.Run("a blank suite name is an error that quotes the name as given", func(t *testing.T) {
		parameter := baseParameter()
		parameter.ApexTestSuiteNames = []string{"A", "   ", "B"}

		_, err := resolveConfig(t, "", parameter)

		if want := messages.Load().Get("error.blankTestSuite", "   "); err == nil || err.Error() != want {
			t.Fatalf("error = %v, want %q", err, want)
		}
		if want := "Blank apex test suite name found: '   '"; !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err, want)
		}
	})

	t.Run("class names that differ only in case are merged and suite names are not", func(t *testing.T) {
		parameter := baseParameter()
		parameter.ApexTestClassNames = []string{"FooTest", "footest"}
		parameter.ApexTestSuiteNames = []string{"Foo", "foo"}

		result := mustResolveConfig(t, "", parameter)

		if !reflect.DeepEqual(result.ApexTestClassNames, []string{"FooTest"}) {
			t.Errorf("test classes = %v, want [FooTest]", result.ApexTestClassNames)
		}
		if !reflect.DeepEqual(result.ApexTestSuiteNames, []string{"Foo", "foo"}) {
			t.Fatalf("test suites = %v, want [Foo foo]", result.ApexTestSuiteNames)
		}
		if &result.ApexTestSuiteNames[0] == &parameter.ApexTestSuiteNames[0] {
			t.Error("the resolved suite names share the array of the input")
		}
	})

	t.Run("suite names are trimmed, an exact repetition is removed and the order given is kept", func(t *testing.T) {
		parameter := baseParameter()
		parameter.ApexTestSuiteNames = []string{"  Beta  ", "Alpha", "Beta"}

		result := mustResolveConfig(t, "", parameter)

		if !reflect.DeepEqual(result.ApexTestSuiteNames, []string{"Beta", "Alpha"}) {
			t.Errorf("test suites = %v, want [Beta Alpha]", result.ApexTestSuiteNames)
		}
	})

	t.Run("no suite names give an empty list", func(t *testing.T) {
		result := mustResolveConfig(t, "", baseParameter())

		if result.ApexTestSuiteNames == nil || len(result.ApexTestSuiteNames) != 0 {
			t.Errorf("test suites = %#v, want an empty list that is not nil", result.ApexTestSuiteNames)
		}
	})
}

func TestParseLineRanges(t *testing.T) {
	cases := []struct {
		name      string
		ranges    []string
		want      map[int]bool
		wantError string
	}{
		{name: "a single number", ranges: []string{"42"}, want: lineSet(42)},
		{name: "a range includes its start and its end", ranges: []string{"1-3"}, want: lineSet(1, 2, 3)},
		{name: "ranges and a number", ranges: []string{"1-3", "10", "20-22"}, want: lineSet(1, 2, 3, 10, 20, 21, 22)},
		{name: "a range whose end is not a number", ranges: []string{"5-abc"}, wantError: "Invalid line range '5-abc'"},
		{name: "nil", ranges: nil, want: nil},
		{name: "an empty list", ranges: []string{}, want: nil},
		{name: "a range without numbers", ranges: []string{"foo-bar"}, wantError: "Invalid line range 'foo-bar'"},
		{name: "an entry that is not a number", ranges: []string{"abc"}, wantError: "Invalid line range 'abc'"},
		{name: "a range whose start is above its end", ranges: []string{"10-5"}, wantError: "Invalid line range '10-5'"},
		{name: "overlapping ranges", ranges: []string{"1-5", "3-8"}, want: lineSet(1, 2, 3, 4, 5, 6, 7, 8)},
		{name: "a list of one number gives a set that is not nil", ranges: []string{"5"}, want: lineSet(5)},
		{name: "a range whose start equals its end", ranges: []string{"5-5"}, want: lineSet(5)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := ParseLineRanges(c.ranges)

			if c.wantError != "" {
				if err == nil {
					t.Fatalf("no error, want %q", c.wantError)
				}
				if want := c.wantError + ": must be a number or range (e.g., '10' or '1-10')"; err.Error() != want {
					t.Errorf("error = %q, want %q", err, want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("ParseLineRanges(%v) = %v, want %v", c.ranges, got, c.want)
			}
		})
	}
}

func TestCompileSkipPatterns(t *testing.T) {
	t.Run("nil gives an empty list", func(t *testing.T) {
		compiled, err := CompileSkipPatterns(nil)

		if err != nil {
			t.Fatal(err)
		}
		if len(compiled) != 0 {
			t.Errorf("compiled %d patterns, want 0", len(compiled))
		}
	})

	t.Run("each pattern is compiled", func(t *testing.T) {
		compiled, err := CompileSkipPatterns([]string{`System\.debug`, `Logger\.`})

		if err != nil {
			t.Fatal(err)
		}
		if len(compiled) != 2 {
			t.Fatalf("compiled %d patterns, want 2", len(compiled))
		}
		if !compiled[0].MatchString("System.debug(x)") {
			t.Error("the first pattern does not match System.debug(x)")
		}
	})

	matches := []struct {
		name    string
		pattern string
		line    string
		want    bool
	}{
		{"a match inside the line", `System\.debug`, `        System.debug("x");`, true},
		{"no match in the line", `System\.debug`, "no logging here", false},
		{"a pattern anchored at the start matches after leading whitespace", `^\s*System`, "    System.debug(x)", true},
		{"a pattern anchored at the end matches the end of the line", `System$`, "   call System", true},
		{"a line that differs only in case does not match", "System", "system.debug(x)", false},
		{"a digit class matches digits", `\d+`, "Integer x = 42;", true},
		{"text outside ASCII matches", "café", "un café ici", true},
		// A backtracking engine needs time exponential in the length of
		// this line.  Upstream also asserts a time limit of 100 ms, which
		// is not asserted here.
		{"nested repetition on a line that does not match", `(a+)+$`, strings.Repeat("a", 40) + "!", false},
	}
	for _, c := range matches {
		t.Run(c.name, func(t *testing.T) {
			compiled, err := CompileSkipPatterns([]string{c.pattern})

			if err != nil {
				t.Fatal(err)
			}
			if got := compiled[0].MatchString(c.line); got != c.want {
				t.Errorf("pattern %q on line %q = %t, want %t", c.pattern, c.line, got, c.want)
			}
		})
	}

	t.Run("one compiled pattern gives the result of each line it is used on", func(t *testing.T) {
		compiled, err := CompileSkipPatterns([]string{`System\.debug`})

		if err != nil {
			t.Fatal(err)
		}
		got := []bool{
			compiled[0].MatchString("System.debug(a);"),
			compiled[0].MatchString("no match here"),
			compiled[0].MatchString("System.debug(b);"),
		}
		if !reflect.DeepEqual(got, []bool{true, false, true}) {
			t.Errorf("results = %v, want [true false true]", got)
		}
	})

	// The text after the pattern is that of Go's regexp package.  It
	// starts with "error parsing regexp", as the text of re2js does.
	invalid := []struct {
		name    string
		pattern string
	}{
		{"an unclosed group and class", "([unclosed"},
		{"a backreference", `(a)\1`},
		{"a lookbehind", "(?<=foo)bar"},
	}
	for _, c := range invalid {
		t.Run(c.name+" is an error", func(t *testing.T) {
			_, err := CompileSkipPatterns([]string{c.pattern})

			if err == nil {
				t.Fatal("no error")
			}
			if prefix := "Invalid skip pattern '" + c.pattern + "': error parsing regexp"; !strings.HasPrefix(err.Error(), prefix) {
				t.Errorf("error = %q, want prefix %q", err, prefix)
			}
		})
	}
}

func TestConfigFileKeysAreMatchedExactly(t *testing.T) {
	t.Chdir(t.TempDir())
	content := `{"Threshold": 80, "SkipPatterns": ["x"], "mutators": {"Include": ["Negation"], "exclude": ["Switch"]}, "lines": ["1-3"]}`
	if err := os.WriteFile(".mutation-testing.json", []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	resolved, err := NewConfigReader(messages.Load()).Resolve(Parameter{ApexClassName: "A", ApexTestClassNames: []string{"T"}})
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Threshold != nil || resolved.SkipPatterns != nil || resolved.IncludeMutators != nil {
		t.Errorf("a key with another capitalization set an option: %+v", resolved)
	}
	if len(resolved.ExcludeMutators) != 1 || resolved.ExcludeMutators[0] != "Switch" || len(resolved.Lines) != 1 {
		t.Errorf("a key spelled exactly did not set its option: %+v", resolved)
	}
}

func TestTestClassNamesAreTrimmedAsJavaScriptTrims(t *testing.T) {
	// String.prototype.trim removes U+FEFF and keeps U+0085.
	names, err := NormalizeClassPerimeter([]string{"\ufeffFirstTest ", "\u00a0SecondTest"}, messages.Load())
	if err != nil || len(names) != 2 || names[0] != "FirstTest" || names[1] != "SecondTest" {
		t.Errorf("names = %q, err = %v", names, err)
	}
	if _, err := NormalizeClassPerimeter([]string{"\u0085"}, messages.Load()); err == nil || !strings.HasPrefix(err.Error(), "Invalid Apex class name") {
		t.Errorf("U+0085 was not kept as a character of the name: %v", err)
	}
}
