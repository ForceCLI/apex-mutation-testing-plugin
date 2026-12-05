package service

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ForceCLI/apex-mutation-testing-plugin/messages"
)

// Transcribed from test/unit/service/skippedTestClassMessage.test.ts and
// the cases of test/unit/service/engineNotice.test.ts that concern
// renderOrgDetail.  Upstream's other cases of engineNotice.test.ts test
// the spinner and the output function, which are not in this package.

func TestFormatSkippedTestClass(t *testing.T) {
	cases := []struct {
		name    string
		skipped SkippedTestClass
		want    string
	}{
		{
			name:    "a class that was not found, without suites",
			skipped: SkippedTestClass{ClassName: "BadTest", Reason: ReasonNotFound},
			want:    "Skipping test class 'BadTest': it could not be found on this org.",
		},
		{
			name:    "a class that is not accessible",
			skipped: SkippedTestClass{ClassName: "MyClasTest", Reason: ReasonNotAccessible},
			want:    "Skipping test class 'MyClasTest': it is not accessible on this org.",
		},
		{
			name:    "a class without coverage",
			skipped: SkippedTestClass{ClassName: "BarTest", Reason: ReasonNoCoverage},
			want:    "Skipping test class 'BarTest': it contributed no covered lines.",
		},
		{
			name:    "the detail of a class that does not compile is written in parentheses",
			skipped: SkippedTestClass{ClassName: "AmtProbeDepTest", Reason: ReasonDoesNotCompile, Detail: "Invalid type: AmtProbeDep at line 3 column 5"},
			want:    "Skipping test class 'AmtProbeDepTest': it does not compile (Invalid type: AmtProbeDep at line 3 column 5).",
		},
		{
			name:    "an empty detail gives no parentheses",
			skipped: SkippedTestClass{ClassName: "X", Reason: ReasonDoesNotCompile, Detail: ""},
			want:    "Skipping test class 'X': it does not compile.",
		},
		{
			name:    "a line break in the detail becomes one space",
			skipped: SkippedTestClass{ClassName: "BrokenTest", Reason: ReasonDoesNotCompile, Detail: "line 3\ncolumn 5: Variable does not exist"},
			want:    "Skipping test class 'BrokenTest': it does not compile (line 3 column 5: Variable does not exist).",
		},
		{
			name:    "a class from a suite that does not compile has the suite and the detail",
			skipped: SkippedTestClass{ClassName: "BrokenTest", Reason: ReasonDoesNotCompile, Detail: "Invalid type: Dep", SuiteNames: []string{"SmokeSuite"}},
			want:    "Skipping test class 'BrokenTest' (contributed by test suite 'SmokeSuite'): it does not compile (Invalid type: Dep).",
		},
		{
			name:    "one suite is written after a space",
			skipped: SkippedTestClass{ClassName: "BadTest", Reason: ReasonNotFound, SuiteNames: []string{"SmokeSuite"}},
			want:    "Skipping test class 'BadTest' (contributed by test suite 'SmokeSuite'): it could not be found on this org.",
		},
		{
			name:    "two suites are quoted and joined in the order given",
			skipped: SkippedTestClass{ClassName: "BarTest", Reason: ReasonNoCoverage, SuiteNames: []string{"SmokeSuite", "RegressionSuite"}},
			want:    "Skipping test class 'BarTest' (contributed by test suite 'SmokeSuite', 'RegressionSuite'): it contributed no covered lines.",
		},
		{
			name:    "an empty list of suites gives no suite text",
			skipped: SkippedTestClass{ClassName: "BadTest", Reason: ReasonNotFound, SuiteNames: []string{}},
			want:    "Skipping test class 'BadTest': it could not be found on this org.",
		},
		{
			name:    "control characters in a suite name become spaces",
			skipped: SkippedTestClass{ClassName: "BadTest", Reason: ReasonNotFound, SuiteNames: []string{"Smoke\u0001Suite\u009FA\nB"}},
			want:    "Skipping test class 'BadTest' (contributed by test suite 'Smoke Suite A B'): it could not be found on this org.",
		},
		{
			name:    "consecutive control characters in a suite name become one space",
			skipped: SkippedTestClass{ClassName: "BadTest", Reason: ReasonNotFound, SuiteNames: []string{"Smoke\u0001\u0002Suite"}},
			want:    "Skipping test class 'BadTest' (contributed by test suite 'Smoke Suite'): it could not be found on this org.",
		},
		{
			name:    "a leading U+001F and a trailing U+007F in a suite name are removed",
			skipped: SkippedTestClass{ClassName: "BadTest", Reason: ReasonNotFound, SuiteNames: []string{"\u001FSmokeSuite\u007F"}},
			want:    "Skipping test class 'BadTest' (contributed by test suite 'SmokeSuite'): it could not be found on this org.",
		},
		{
			name:    "the line separator U+2028 and the paragraph separator U+2029 become spaces",
			skipped: SkippedTestClass{ClassName: "BadTest", Reason: ReasonNotFound, SuiteNames: []string{"Smoke\u2028Suite\u2029A"}},
			want:    "Skipping test class 'BadTest' (contributed by test suite 'Smoke Suite A'): it could not be found on this org.",
		},
		{
			name:    "the bidirectional controls U+202E and U+2066 become spaces",
			skipped: SkippedTestClass{ClassName: "BadTest", Reason: ReasonNotFound, SuiteNames: []string{"Smoke\u202eSuite\u2066A"}},
			want:    "Skipping test class 'BadTest' (contributed by test suite 'Smoke Suite A'): it could not be found on this org.",
		},
		{
			name:    "the Arabic letter mark U+061C and the word joiner U+2060 become spaces",
			skipped: SkippedTestClass{ClassName: "BadTest", Reason: ReasonNotFound, SuiteNames: []string{"Smoke\u061cSuite\u2060A"}},
			want:    "Skipping test class 'BadTest' (contributed by test suite 'Smoke Suite A'): it could not be found on this org.",
		},
		{
			name:    "the zero-width characters U+200B and U+FEFF become spaces",
			skipped: SkippedTestClass{ClassName: "BadTest", Reason: ReasonNotFound, SuiteNames: []string{"Smoke\u200bSuite\ufeffA"}},
			want:    "Skipping test class 'BadTest' (contributed by test suite 'Smoke Suite A'): it could not be found on this org.",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := FormatSkippedTestClass(c.skipped, messages.Load()); got != c.want {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestFormatSkippedTestClasses(t *testing.T) {
	t.Run("two classes give two sentences in the order given", func(t *testing.T) {
		skipped := []SkippedTestClass{
			{ClassName: "BadTest", Reason: ReasonNotFound},
			{ClassName: "BarTest", Reason: ReasonNoCoverage},
		}

		got := FormatSkippedTestClasses(skipped, messages.Load())

		want := []string{
			"Skipping test class 'BadTest': it could not be found on this org.",
			"Skipping test class 'BarTest': it contributed no covered lines.",
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	})

	t.Run("no classes give no sentences", func(t *testing.T) {
		got := FormatSkippedTestClasses([]SkippedTestClass{}, messages.Load())

		if got == nil || len(got) != 0 {
			t.Errorf("got %#v, want an empty list that is not nil", got)
		}
	})
}

func TestSanitizeForDisplay(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  string
	}{
		{"text without control characters is unchanged", "Invalid type: Dep", "Invalid type: Dep"},
		{"a control character after a space adds no second space", "a \nb", "a b"},
		{"a control character before a space keeps both spaces", "a\n b", "a  b"},
		{"spaces at both ends are removed", "  a  ", "a"},
		{"only control characters give an empty text", "\n\t\u0001", ""},
		{"a character outside the Basic Multilingual Plane is kept", "a\U0001F600b", "a\U0001F600b"},
		{"the no-break space U+00A0 at the ends is removed", "\u00a0a\u00a0", "a"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := SanitizeForDisplay(c.value); got != c.want {
				t.Errorf("SanitizeForDisplay(%q) = %q, want %q", c.value, got, c.want)
			}
		})
	}
}

func TestRenderOrgDetail(t *testing.T) {
	cases := []struct {
		name   string
		detail string
		want   string
	}{
		{
			name:   "text without control characters and within the limit is unchanged",
			detail: "View Setup permission required",
			want:   "View Setup permission required",
		},
		{
			name:   "a bidirectional control and a line break become spaces",
			detail: "View Setup\u202erequired\nsecond line",
			want:   "View Setup required second line",
		},
		{
			name:   "text of 5000 characters is cut to 200 characters and an ellipsis",
			detail: strings.Repeat("x", 5000),
			want:   strings.Repeat("x", 200) + "…",
		},
		{
			name:   "text of exactly 200 characters is unchanged",
			detail: strings.Repeat("x", 200),
			want:   strings.Repeat("x", 200),
		},
		// Cutting before sanitizing would cut inside the line breaks and
		// drop "END".
		{
			name:   "control characters are replaced before the text is cut",
			detail: strings.Repeat("x", 195) + strings.Repeat("\n", 10) + "END",
			want:   strings.Repeat("x", 195) + " END",
		},
		{
			name:   "a character outside the Basic Multilingual Plane at position 200 is kept whole",
			detail: strings.Repeat("x", 199) + "\U0001F600" + strings.Repeat("y", 50),
			want:   strings.Repeat("x", 199) + "\U0001F600…",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := RenderOrgDetail(c.detail)

			if got != c.want {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
			if !utf8.ValidString(got) {
				t.Errorf("result %q is not valid UTF-8", got)
			}
		})
	}
}
