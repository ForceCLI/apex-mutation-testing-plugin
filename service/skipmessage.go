package service

import (
	"strings"

	"github.com/ForceCLI/apex-mutation-testing-plugin/messages"
)

var reasonKeys = map[string]string{
	ReasonNotFound:       "info.reasonNotFound",
	ReasonNotAccessible:  "info.reasonNotAccessible",
	ReasonDoesNotCompile: "info.reasonDoesNotCompile",
	ReasonNoCoverage:     "info.reasonNoCoverage",
}

// controlCharacterRanges are the characters replaced before text from the
// org is printed: control characters, and the invisible and bidirectional
// formatting characters that can reorder or hide text in a terminal.
var controlCharacterRanges = [][2]rune{
	{0x00, 0x1f},
	{0x7f, 0x9f},
	{0x061c, 0x061c},
	{0x200b, 0x200f},
	{0x2028, 0x2029},
	{0x202a, 0x202e},
	{0x2060, 0x2069},
	{0xfeff, 0xfeff},
}

func isControlCharacter(character rune) bool {
	for _, bounds := range controlCharacterRanges {
		if character >= bounds[0] && character <= bounds[1] {
			return true
		}
	}
	return false
}

// SanitizeForDisplay replaces each run of control characters with one
// space and trims the result.
func SanitizeForDisplay(value string) string {
	var folded strings.Builder
	endsWithSpace := false
	for _, character := range value {
		if !isControlCharacter(character) {
			folded.WriteRune(character)
			endsWithSpace = character == ' '
			continue
		}
		if !endsWithSpace {
			folded.WriteByte(' ')
			endsWithSpace = true
		}
	}
	return TrimSpaceLikeJavaScript(folded.String())
}

// TrimSpaceLikeJavaScript removes the characters String.prototype.trim
// removes.  They differ from those of strings.TrimSpace: U+FEFF is among
// them and U+0085 is not.
func TrimSpaceLikeJavaScript(value string) string {
	return strings.TrimFunc(value, func(r rune) bool {
		switch r {
		case ' ', '\u00a0', '\u1680', '\u202f', '\u205f', '\u3000', '\u2028', '\u2029', '\ufeff', '\t', '\n', '\v', '\f', '\r':
			return true
		}
		return r >= '\u2000' && r <= '\u200a'
	})
}

func suiteClause(suiteNames []string, m *messages.Messages) string {
	if len(suiteNames) == 0 {
		return ""
	}
	quoted := make([]string, len(suiteNames))
	for index, name := range suiteNames {
		quoted[index] = "'" + SanitizeForDisplay(name) + "'"
	}
	return " " + m.Get("info.contributedBySuite", strings.Join(quoted, ", "))
}

// FormatSkippedTestClass returns the sentence that says why a test class
// is not used.
func FormatSkippedTestClass(skipped SkippedTestClass, m *messages.Messages) string {
	var reason string
	if skipped.Reason == ReasonDoesNotCompile {
		detail := SanitizeForDisplay(skipped.Detail)
		if detail != "" {
			detail = " (" + detail + ")"
		}
		reason = m.Get(reasonKeys[skipped.Reason], detail)
	} else {
		reason = m.Get(reasonKeys[skipped.Reason])
	}
	return m.Get("info.testClassNotUsable", skipped.ClassName, suiteClause(skipped.SuiteNames, m), reason)
}

// FormatSkippedTestClasses returns one sentence for each skipped class.
func FormatSkippedTestClasses(skipped []SkippedTestClass, m *messages.Messages) []string {
	sentences := make([]string, len(skipped))
	for index, entry := range skipped {
		sentences[index] = FormatSkippedTestClass(entry, m)
	}
	return sentences
}

const maxOrgErrorDetailLength = 200

// RenderOrgDetail prepares an error text of the org for display: it is
// sanitized and cut to 200 characters.
func RenderOrgDetail(detail string) string {
	sanitized := SanitizeForDisplay(detail)
	characters := []rune(sanitized)
	if len(characters) <= maxOrgErrorDetailLength {
		return sanitized
	}
	return string(characters[:maxOrgErrorDetailLength]) + "…"
}
