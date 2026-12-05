package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/ForceCLI/apex-mutation-testing-plugin/messages"
	"github.com/ForceCLI/apex-mutation-testing-plugin/mutator"
)

const defaultConfigFile = ".mutation-testing.json"

var (
	apexClassNamePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)
	lineRangePattern     = regexp.MustCompile(`^\d+(-\d+)?$`)
)

// includeExclude is an "include" and an "exclude" list of a configuration
// file.
type includeExclude struct {
	Include []string
	Exclude []string
}

// fileConfig is the content of a configuration file.
type fileConfig struct {
	Mutators         *includeExclude
	TestMethods      *includeExclude
	Threshold        *float64
	SkipPatterns     []string
	Lines            []string
	MutationGrouping *bool
}

// decodeKey reads the member of a JSON object whose key is spelled exactly
// as given.  encoding/json alone would also accept other capitalizations.
func decodeKey(object map[string]json.RawMessage, key string, target any) error {
	raw, ok := object[key]
	if !ok {
		return nil
	}
	return json.Unmarshal(raw, target)
}

func (c *includeExclude) UnmarshalJSON(data []byte) error {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(data, &object); err != nil {
		return err
	}
	if err := decodeKey(object, "include", &c.Include); err != nil {
		return err
	}
	return decodeKey(object, "exclude", &c.Exclude)
}

func (c *fileConfig) UnmarshalJSON(data []byte) error {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(data, &object); err != nil {
		return err
	}
	members := []struct {
		key    string
		target any
	}{
		{"mutators", &c.Mutators},
		{"testMethods", &c.TestMethods},
		{"threshold", &c.Threshold},
		{"skipPatterns", &c.SkipPatterns},
		{"lines", &c.Lines},
		{"mutationGrouping", &c.MutationGrouping},
	}
	for _, member := range members {
		if err := decodeKey(object, member.key, member.target); err != nil {
			return err
		}
	}
	return nil
}

// ConfigReader merges the options of the command line with those of the
// configuration file and checks them.
type ConfigReader struct {
	messages *messages.Messages
}

func NewConfigReader(m *messages.Messages) *ConfigReader {
	return &ConfigReader{messages: m}
}

// Resolve returns the parameter with the values of the configuration file
// for the options the command line did not give.  The file is the one
// named, or ".mutation-testing.json" in the working directory; a file that
// does not exist is not an error.
func (r *ConfigReader) Resolve(parameter Parameter) (Parameter, error) {
	if err := assertClassName(parameter.ApexClassName, r.messages); err != nil {
		return Parameter{}, err
	}
	path := parameter.ConfigFile
	if path == "" {
		path = defaultConfigFile
	}
	config, err := readConfigFile(path)
	if err != nil {
		return Parameter{}, err
	}
	resolved := parameter
	if resolved.ApexTestClassNames, err = NormalizeClassPerimeter(parameter.ApexTestClassNames, r.messages); err != nil {
		return Parameter{}, err
	}
	if resolved.ApexTestSuiteNames, err = normalizeNames(parameter.ApexTestSuiteNames, func(name string) string { return name }, r.messages, "error.blankTestSuite"); err != nil {
		return Parameter{}, err
	}
	if config != nil {
		if config.Mutators != nil {
			if resolved.IncludeMutators == nil {
				resolved.IncludeMutators = config.Mutators.Include
			}
			if resolved.ExcludeMutators == nil {
				resolved.ExcludeMutators = config.Mutators.Exclude
			}
		}
		if config.TestMethods != nil {
			if resolved.IncludeTestMethods == nil {
				resolved.IncludeTestMethods = config.TestMethods.Include
			}
			if resolved.ExcludeTestMethods == nil {
				resolved.ExcludeTestMethods = config.TestMethods.Exclude
			}
		}
		if resolved.Threshold == nil {
			resolved.Threshold = config.Threshold
		}
		if resolved.SkipPatterns == nil {
			resolved.SkipPatterns = config.SkipPatterns
		}
		if resolved.Lines == nil {
			resolved.Lines = config.Lines
		}
		if resolved.MutationGrouping == nil {
			resolved.MutationGrouping = config.MutationGrouping
		}
	}
	if err := validate(resolved); err != nil {
		return Parameter{}, err
	}
	return resolved, nil
}

func readConfigFile(path string) (*fileConfig, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err
		}
		return nil, fmt.Errorf("Failed to parse config file '%s': %s", path, err)
	}
	// A file whose content is valid JSON other than an object sets no
	// option.
	var value any
	if err := json.Unmarshal(content, &value); err != nil {
		return nil, fmt.Errorf("Failed to parse config file '%s': %s", path, err)
	}
	if _, isObject := value.(map[string]any); !isObject {
		return nil, nil
	}
	var config fileConfig
	if err := json.Unmarshal(content, &config); err != nil {
		return nil, fmt.Errorf("Failed to parse config file '%s': %s", path, err)
	}
	return &config, nil
}

func invalidLineRange(text string) error {
	return fmt.Errorf("Invalid line range '%s': must be a number or range (e.g., '10' or '1-10')", text)
}

// ParseLineRanges returns the lines named by entries such as "10" and
// "1-10", or nil when there are no entries.
func ParseLineRanges(ranges []string) (map[int]bool, error) {
	if len(ranges) == 0 {
		return nil, nil
	}
	lines := map[int]bool{}
	for _, text := range ranges {
		if !strings.Contains(text, "-") {
			value, err := strconv.Atoi(strings.TrimSpace(text))
			if err != nil {
				return nil, invalidLineRange(text)
			}
			lines[value] = true
			continue
		}
		parts := strings.Split(text, "-")
		start, startErr := strconv.Atoi(strings.TrimSpace(parts[0]))
		end, endErr := strconv.Atoi(strings.TrimSpace(parts[1]))
		if startErr != nil || endErr != nil || start > end {
			return nil, invalidLineRange(text)
		}
		for line := start; line <= end; line++ {
			lines[line] = true
		}
	}
	return lines, nil
}

// CompileSkipPatterns compiles RE2 patterns.  A line that a pattern
// matches anywhere is not mutated.
func CompileSkipPatterns(patterns []string) ([]mutator.SkipPattern, error) {
	compiled := []mutator.SkipPattern{}
	for _, pattern := range patterns {
		expression, err := regexp.Compile(pattern)
		if err != nil {
			return nil, fmt.Errorf("Invalid skip pattern '%s': %s", pattern, err)
		}
		compiled = append(compiled, expression)
	}
	return compiled, nil
}

// normalizeNames trims each name, refuses a blank one and removes the
// names whose key was seen before, keeping the first spelling.
func normalizeNames(names []string, keyOf func(string) string, m *messages.Messages, blankMessageKey string) ([]string, error) {
	seen := map[string]bool{}
	normalized := []string{}
	for _, raw := range names {
		trimmed := TrimSpaceLikeJavaScript(raw)
		if trimmed == "" {
			return nil, errors.New(m.Get(blankMessageKey, raw))
		}
		key := keyOf(trimmed)
		if !seen[key] {
			seen[key] = true
			normalized = append(normalized, trimmed)
		}
	}
	return normalized, nil
}

// NormalizeClassPerimeter returns the test class names trimmed and without
// repetitions, compared without regard to case, and checks that each is an
// Apex identifier.
func NormalizeClassPerimeter(names []string, m *messages.Messages) ([]string, error) {
	normalized, err := normalizeNames(names, strings.ToLower, m, "error.blankTestClass")
	if err != nil {
		return nil, err
	}
	for _, name := range normalized {
		if err := assertClassName(name, m); err != nil {
			return nil, err
		}
	}
	return normalized, nil
}

func assertClassName(name string, m *messages.Messages) error {
	if !apexClassNamePattern.MatchString(name) {
		return errors.New(m.Get("error.invalidClassName", name))
	}
	return nil
}

func validate(parameter Parameter) error {
	if parameter.IncludeMutators != nil && parameter.ExcludeMutators != nil {
		return errors.New("Cannot specify both includeMutators and excludeMutators")
	}
	if parameter.IncludeTestMethods != nil && parameter.ExcludeTestMethods != nil {
		return errors.New("Cannot specify both includeTestMethods and excludeTestMethods")
	}
	if threshold := parameter.Threshold; threshold != nil && (*threshold < 0 || *threshold > 100) {
		return errors.New("Threshold must be between 0 and 100")
	}
	for _, text := range parameter.Lines {
		if !lineRangePattern.MatchString(text) {
			return invalidLineRange(text)
		}
		if start, end, isRange := strings.Cut(text, "-"); isRange {
			first, _ := strconv.ParseFloat(start, 64)
			last, _ := strconv.ParseFloat(end, 64)
			if first > last {
				return fmt.Errorf("Invalid line range '%s': start must be less than or equal to end", text)
			}
		}
	}
	return nil
}
