package messages

import (
	"slices"
	"testing"
)

func TestFormatFollowsNodeUtilFormat(t *testing.T) {
	cases := []struct {
		template string
		args     []any
		want     string
	}{
		{"Mutation score: %s%", []any{33.333333333333336}, "Mutation score: 33.333333333333336%"},
		{"(%s%% fewer deployments, lower bound %s)%s", []any{"60", "2", " — x"}, "(60% fewer deployments, lower bound 2) — x"},
		{"%s line(s)", []any{3}, "3 line(s)"},
		{"no placeholder", []any{"extra"}, "no placeholder extra"},
		{"missing %s and %s", []any{"one"}, "missing one and %s"},
		{"literal \\nError: %s", []any{"B"}, "literal \\nError: B"},
	}
	for _, c := range cases {
		if got := Format(c.template, c.args...); got != c.want {
			t.Errorf("Format(%q) = %q, want %q", c.template, got, c.want)
		}
	}
}

// The expected texts are those the message loader of the sf CLI returns
// for the same file.
func TestMessagesMatchTheLoaderOfTheSfCli(t *testing.T) {
	m := Load()
	if got, want := m.Get("error.compilabilityCheckFailed", "A", "B"), "The Apex class 'A' does not compile on the target org. This can happen when a dependency was modified after the class was last deployed. Fix compilation errors before running mutation testing.\\nError: B"; got != want {
		t.Errorf("compilabilityCheckFailed = %q", got)
	}
	if got, want := m.Get("error.noUsableTestClass", "A", "x\ny"), "No usable Apex test class remains in the perimeter for 'A'. The following test class(es) were skipped:\nx\ny"; got != want {
		t.Errorf("noUsableTestClass = %q", got)
	}
	if got, want := m.Get("info.EncourageSponsorship"), "💡 Enjoying apex-mutation-testing?\nYour contribution helps us provide fast support 🚀 and high quality features 🔥\nBecome a sponsor: https://github.com/sponsors/scolladon 💙"; got != want {
		t.Errorf("EncourageSponsorship = %q", got)
	}
	if got, want := m.Get("description"), "The Apex Mutation Testing plugin helps evaluate the effectiveness of your Apex test classes by introducing mutations into your code and checking if your tests can detect these changes:\n\nThe plugin provides insights into how trustworthy your test suite is by measuring its ability to catch intentional code changes."; got != want {
		t.Errorf("description = %q", got)
	}
	examples := m.List("examples")
	want := []string{
		"Run mutation testing on a class with its test file:\n<%= config.bin %> <%= command.id %> --apex-class MyClass --test-class MyClassTest",
		"Preview mutations without running them:\n<%= config.bin %> <%= command.id %> --apex-class MyClass --test-class MyClassTest --dry-run",
		"Run mutation testing on a class covered by multiple test classes:\n<%= config.bin %> <%= command.id %> --apex-class MyClass --test-class MyClassTest,MyClassTest2",
		"Run mutation testing on a class covered by an Apex test suite:\n<%= config.bin %> <%= command.id %> --apex-class MyClass --test-suite MyTestSuite",
	}
	if !slices.Equal(examples, want) {
		t.Errorf("examples = %q", examples)
	}
	if m.Get("no.such.key") != "no.such.key" || m.Has("no.such.key") || !m.Has("summary") {
		t.Errorf("unknown key handling")
	}
}
