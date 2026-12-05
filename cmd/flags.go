package cmd

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/spf13/pflag"

	"github.com/ForceCLI/apex-mutation-testing-plugin/messages"
	"github.com/ForceCLI/apex-mutation-testing-plugin/service"
)

// multipleFlags are the flags that take several values: each value after
// the flag that is not itself a flag is one more value.
var multipleFlags = []string{"test-class", "test-suite", "include-mutators", "exclude-mutators", "include-test-methods", "exclude-test-methods", "skip-patterns", "lines"}

// delimitedFlags are the flags whose values are also split at commas.
var delimitedFlags = map[string]bool{"test-class": true, "test-suite": true}

func defineFlags() *pflag.FlagSet {
	m := messages.Load()
	flags := pflag.NewFlagSet(commandID, pflag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.SortFlags = false
	flags.StringP("apex-class", "c", "", m.Get("flags.apex-class.summary"))
	flags.StringArrayP("test-class", "t", nil, m.Get("flags.test-class.summary"))
	flags.StringArray("test-suite", nil, m.Get("flags.test-suite.summary"))
	flags.StringP("report-dir", "r", "mutations", m.Get("flags.report-dir.summary"))
	flags.BoolP("dry-run", "d", false, m.Get("flags.dry-run.summary"))
	flags.StringArray("include-mutators", nil, m.Get("flags.include-mutators.summary"))
	flags.StringArray("exclude-mutators", nil, m.Get("flags.exclude-mutators.summary"))
	flags.StringArray("include-test-methods", nil, m.Get("flags.include-test-methods.summary"))
	flags.StringArray("exclude-test-methods", nil, m.Get("flags.exclude-test-methods.summary"))
	flags.String("threshold", "", m.Get("flags.threshold.summary"))
	flags.StringArrayP("skip-patterns", "s", nil, m.Get("flags.skip-patterns.summary"))
	flags.StringArrayP("lines", "l", nil, m.Get("flags.lines.summary"))
	flags.String("config-file", "", m.Get("flags.config-file.summary"))
	flags.Bool("mutation-grouping", false, m.Get("flags.mutation-grouping.summary"))
	flags.StringP("target-org", "o", "", "Username or alias of the target org. Not required if the `target-org` configuration variable is already set.")
	flags.String("api-version", "", "Override the api version used for api requests made by this command")
	flags.Bool("json", false, "Format output as json.")
	flags.BoolP("help", "h", false, "Show help for the command.")
	return flags
}

// expandMultiple rewrites "--flag a b" as "--flag a --flag b" for the
// flags that take several values, as the sf CLI reads them.
func expandMultiple(args []string, flags *pflag.FlagSet) []string {
	multiple := map[string]bool{}
	for _, name := range multipleFlags {
		multiple[name] = true
	}
	lookup := func(arg string) *pflag.Flag {
		if name, ok := strings.CutPrefix(arg, "--"); ok {
			name, _, _ = strings.Cut(name, "=")
			return flags.Lookup(name)
		}
		if len(arg) == 2 {
			return flags.ShorthandLookup(arg[1:])
		}
		return nil
	}
	var expanded []string
	current := ""
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			return append(expanded, args[index:]...)
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			if current != "" {
				expanded = append(expanded, "--"+current)
			}
			expanded = append(expanded, arg)
			continue
		}
		expanded = append(expanded, arg)
		current = ""
		flag := lookup(arg)
		if flag == nil || flag.Value.Type() == "bool" || strings.Contains(arg, "=") {
			if flag != nil && multiple[flag.Name] {
				current = flag.Name
			}
			continue
		}
		// The next argument is the value of the flag.
		if index+1 < len(args) {
			index++
			expanded = append(expanded, args[index])
		}
		if multiple[flag.Name] {
			current = flag.Name
		}
	}
	return expanded
}

var (
	missingValueLong  = regexp.MustCompile(`^flag needs an argument: --(.+)$`)
	missingValueShort = regexp.MustCompile(`^flag needs an argument: '(.)' in -`)
)

// parseErrorText returns the text the sf CLI prints for a flag error.
func parseErrorText(err error, flags *pflag.FlagSet) string {
	text := err.Error()
	if name, ok := strings.CutPrefix(text, "unknown flag: "); ok {
		return "Nonexistent flag: " + name
	}
	if name, ok := strings.CutPrefix(text, "unknown shorthand flag: "); ok {
		if _, shorthand, found := strings.Cut(name, " in "); found {
			return "Nonexistent flag: " + shorthand
		}
		return "Nonexistent flag: " + name
	}
	if match := missingValueLong.FindStringSubmatch(text); match != nil {
		return "Flag --" + match[1] + " expects a value"
	}
	if match := missingValueShort.FindStringSubmatch(text); match != nil {
		if flag := flags.ShorthandLookup(match[1]); flag != nil {
			return "Flag --" + flag.Name + " expects a value"
		}
	}
	return text
}

// invocation is one run of the command.
type invocation struct {
	flags    *pflag.FlagSet
	ui       *ui
	warnings []string
}

func (i *invocation) given(name string) bool { return i.flags.Changed(name) }

// values returns the values of a flag that takes several, or nil when the
// flag was not given.
func (i *invocation) values(name string) []string {
	if !i.given(name) {
		return nil
	}
	raw, _ := i.flags.GetStringArray(name)
	if !delimitedFlags[name] {
		return raw
	}
	values := []string{}
	for _, each := range raw {
		for _, part := range splitUnescaped(each, ',') {
			part = strings.ReplaceAll(service.TrimSpaceLikeJavaScript(part), `\,`, ",")
			if len(part) >= 2 && (part[0] == '"' || part[0] == '\'') && part[len(part)-1] == part[0] {
				part = part[1 : len(part)-1]
			}
			values = append(values, part)
		}
	}
	return values
}

// splitUnescaped splits a value at each delimiter that no backslash
// precedes.
func splitUnescaped(value string, delimiter byte) []string {
	var parts []string
	start := 0
	for index := 0; index < len(value); index++ {
		if value[index] == delimiter && (index == 0 || value[index-1] != '\\') {
			parts = append(parts, value[start:index])
			start = index + 1
		}
	}
	return append(parts, value[start:])
}

func parsingError(name, reason string) error {
	return &commandError{name: "Error", message: fmt.Sprintf("Parsing --%s \n\t%s\nSee more help with --help", name, reason), exitCode: 2}
}

var integerPattern = regexp.MustCompile(`^-?\d+$`)

func (i *invocation) checkReportDir() error {
	path, _ := i.flags.GetString("report-dir")
	info, err := os.Stat(path)
	if err != nil {
		return parsingError("report-dir", "No directory found at "+path)
	}
	if !info.IsDir() {
		return parsingError("report-dir", path+" exists but is not a directory")
	}
	return nil
}

// checkDefaultReportDir checks the report directory when it was not given
// on the command line.  Upstream does not: a missing default directory
// fails there after the run, when the report is written.  The check comes
// after the other flag checks, so that their errors are reported as
// upstream reports them.
func (i *invocation) checkDefaultReportDir() error {
	if i.given("report-dir") {
		return nil
	}
	return i.checkReportDir()
}

// checkValues checks the values of the flags that the sf CLI checks while
// it reads them: the report directory and the configuration file must
// exist, and the threshold must be an integer from 0 to 100.  The default
// report directory is checked by checkDefaultReportDir.
func (i *invocation) checkValues() (threshold *float64, err error) {
	if i.given("report-dir") {
		if err := i.checkReportDir(); err != nil {
			return nil, err
		}
	}
	if i.given("threshold") {
		text, _ := i.flags.GetString("threshold")
		if !integerPattern.MatchString(text) {
			return nil, parsingError("threshold", "Expected an integer but received: "+text)
		}
		value, _ := strconv.ParseFloat(text, 64)
		if value < 0 {
			return nil, parsingError("threshold", "Expected an integer greater than or equal to 0 but received: "+text)
		}
		if value > 100 {
			return nil, parsingError("threshold", "Expected an integer less than or equal to 100 but received: "+text)
		}
		threshold = &value
	}
	if i.given("config-file") {
		path, _ := i.flags.GetString("config-file")
		info, statErr := os.Stat(path)
		if statErr != nil {
			return nil, parsingError("config-file", "No file found at "+path)
		}
		if info.IsDir() {
			return nil, parsingError("config-file", path+" exists but is not a file")
		}
	}
	return threshold, nil
}

// checkRelations checks the flags that are required and those that
// exclude each other.  It reports every failure, each once, in the order
// the flags are defined.
func (i *invocation) checkRelations() error {
	var reasons []string
	add := func(reason string) {
		for _, each := range reasons {
			if each == reason {
				return
			}
		}
		reasons = append(reasons, reason)
	}
	exclusive := func(name, other string) {
		if i.given(name) && i.given(other) {
			add(fmt.Sprintf("--%s=%s cannot also be provided when using --%s", other, strings.Join(i.values(other), ","), name))
		}
	}
	if !i.given("apex-class") {
		add("Missing required flag apex-class")
	}
	if !i.given("test-class") && !i.given("test-suite") {
		add("At least one of the following must be provided: --test-class, --test-suite")
	}
	exclusive("include-mutators", "exclude-mutators")
	exclusive("exclude-mutators", "include-mutators")
	exclusive("include-test-methods", "exclude-test-methods")
	exclusive("exclude-test-methods", "include-test-methods")
	if len(reasons) == 0 {
		return nil
	}
	noun := "error"
	if len(reasons) > 1 {
		noun = "errors"
	}
	return usageError(fmt.Sprintf("The following %s occurred:\n  %s", noun, strings.Join(reasons, "\n  ")))
}

const helpWidth = 100

// flagHelp lists the selected flags as the help of the sf CLI does: the
// flags that have a one-letter form first, in the order of the letters,
// then the others by name.
func flagHelp(flags *pflag.FlagSet, selected func(flag *pflag.Flag) bool) string {
	multiple := map[string]bool{}
	for _, name := range multipleFlags {
		multiple[name] = true
	}
	var listed []*pflag.Flag
	flags.VisitAll(func(flag *pflag.Flag) {
		if selected(flag) {
			listed = append(listed, flag)
		}
	})
	sort.SliceStable(listed, func(i, j int) bool {
		a, b := listed[i], listed[j]
		if (a.Shorthand == "") != (b.Shorthand == "") {
			return a.Shorthand != ""
		}
		if a.Shorthand != b.Shorthand {
			return a.Shorthand < b.Shorthand
		}
		return a.Name < b.Name
	})
	labels := make([]string, len(listed))
	labelWidth := 0
	for index, flag := range listed {
		label := "    --" + flag.Name
		if flag.Shorthand != "" {
			label = "-" + flag.Shorthand + ", --" + flag.Name
		}
		if flag.Value.Type() != "bool" {
			label += "=<value>"
		}
		if multiple[flag.Name] {
			label += "..."
		}
		labels[index] = label
		labelWidth = max(labelWidth, len(label))
	}
	var out strings.Builder
	for index, flag := range listed {
		summary := flag.Usage
		switch {
		case flag.Name == "apex-class":
			summary = "(required) " + summary
		case flag.DefValue != "" && flag.Value.Type() == "string":
			summary = "[default: " + flag.DefValue + "] " + summary
		}
		indent := strings.Repeat(" ", labelWidth+4)
		for number, line := range wrap(summary, helpWidth-len(indent)) {
			if number == 0 {
				out.WriteString("  " + labels[index] + strings.Repeat(" ", labelWidth-len(labels[index])) + "  " + line + "\n")
			} else {
				out.WriteString(indent + line + "\n")
			}
		}
	}
	return out.String()
}

// wrap breaks a text into lines of at most width characters, at spaces.
func wrap(text string, width int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		if line != "" && utf8.RuneCountInString(line)+1+utf8.RuneCountInString(word) > width {
			lines = append(lines, line)
			line = word
			continue
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	return append(lines, line)
}
