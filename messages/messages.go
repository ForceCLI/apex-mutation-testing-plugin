// Package messages holds the texts of the command.  The message file is
// that of apex-mutation-testing 1.8.0: a "# key" line followed by the text
// of the message.
package messages

import (
	_ "embed"
	"fmt"
	"strings"
)

//go:embed apex.mutation.test.run.md
var content string

// Messages are the texts of the command, by key.
type Messages struct {
	texts map[string]string
}

var loaded = parse(content)

// Load returns the messages of the command.
func Load() *Messages { return loaded }

func parse(content string) *Messages {
	messages := &Messages{texts: map[string]string{}}
	key := ""
	var lines []string
	flush := func() {
		if key != "" {
			messages.texts[key] = strings.TrimSpace(strings.Join(lines, "\n"))
		}
		lines = nil
	}
	for _, line := range strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n") {
		if name, ok := strings.CutPrefix(line, "# "); ok {
			flush()
			key = strings.TrimSpace(name)
			continue
		}
		lines = append(lines, line)
	}
	flush()
	return messages
}

// Get returns the text for a key with its placeholders replaced by the
// arguments, as Format does.  An unknown key is returned as it is.
func (m *Messages) Get(key string, args ...any) string {
	template, ok := m.texts[key]
	if !ok {
		return key
	}
	return Format(template, args...)
}

// Has reports whether there is a text for a key.
func (m *Messages) Has(key string) bool {
	_, ok := m.texts[key]
	return ok
}

// List returns the items of a message written as a list: one item for
// each "- " line, with the lines that follow it joined to it without their
// indentation.
func (m *Messages) List(key string) []string {
	var items []string
	for _, line := range strings.Split(m.texts[key], "\n") {
		if item, ok := strings.CutPrefix(line, "- "); ok {
			items = append(items, strings.TrimSpace(item))
		} else if len(items) > 0 && strings.TrimSpace(line) != "" {
			items[len(items)-1] += "\n" + strings.TrimSpace(line)
		}
	}
	return items
}

// Format replaces each "%s" of a template with the next argument and each
// "%%" with "%", as util.format of Node.js does.  A "%s" without an
// argument is kept, and arguments without a "%s" are appended, separated
// by spaces.
func Format(template string, args ...any) string {
	var out strings.Builder
	next := 0
	for index := 0; index < len(template); index++ {
		if template[index] != '%' || index+1 >= len(template) {
			out.WriteByte(template[index])
			continue
		}
		switch template[index+1] {
		case 's':
			if next < len(args) {
				out.WriteString(fmt.Sprint(args[next]))
				next++
			} else {
				out.WriteString("%s")
			}
			index++
		case '%':
			out.WriteByte('%')
			index++
		default:
			out.WriteByte('%')
		}
	}
	for ; next < len(args); next++ {
		out.WriteString(" " + fmt.Sprint(args[next]))
	}
	return out.String()
}
