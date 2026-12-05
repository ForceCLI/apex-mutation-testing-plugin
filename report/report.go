// Package report writes the HTML report of a mutation testing run.  The
// page holds the result in the mutation-testing-report-schema 2.0.0 format
// and the mutation-testing-elements 3.9.0 script that displays it.
package report

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ForceCLI/apex-mutation-testing-plugin/service"
)

//go:embed mutation-test-elements.js
var elementsBundle string

type position struct {
	Line   int `json:"line"`
	Column int `json:"column"`
}

type location struct {
	Start position `json:"start"`
	End   position `json:"end"`
}

type mutant struct {
	ID             string   `json:"id"`
	MutatorName    string   `json:"mutatorName"`
	Replacement    string   `json:"replacement"`
	Status         string   `json:"status"`
	StatusReason   string   `json:"statusReason,omitempty"`
	Static         bool     `json:"static"`
	CoveredBy      []string `json:"coveredBy,omitempty"`
	KilledBy       []string `json:"killedBy,omitempty"`
	TestsCompleted int      `json:"testsCompleted"`
	Location       location `json:"location"`
}

type file struct {
	Language string   `json:"language"`
	Source   string   `json:"source"`
	Mutants  []mutant `json:"mutants"`
}

type test struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type testFile struct {
	name  string
	tests []test
}

// testFiles is written as a JSON object whose keys keep the order of the
// test classes of the run.
type testFiles []testFile

func (f testFiles) MarshalJSON() ([]byte, error) {
	var out bytes.Buffer
	out.WriteByte('{')
	for index, each := range f {
		if index > 0 {
			out.WriteByte(',')
		}
		if err := encode(&out, each.name); err != nil {
			return nil, err
		}
		out.WriteString(`:{"tests":`)
		if err := encode(&out, each.tests); err != nil {
			return nil, err
		}
		out.WriteByte('}')
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}

type thresholds struct {
	High int `json:"high"`
	Low  int `json:"low"`
}

// document is the report.  TestFiles is nil when the report has no test
// section.
type document struct {
	SchemaVersion string
	Thresholds    thresholds
	Files         map[string]file
	TestFiles     testFiles
}

// encode writes a value as JSON without the escaping of "<", ">" and "&"
// that encoding/json applies by default, and without a final newline.
func encode(out *bytes.Buffer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return err
	}
	out.Truncate(out.Len() - 1)
	return nil
}

// build returns the report document of a result.
func build(result *service.Result) document {
	doc := document{SchemaVersion: "2.0.0", Thresholds: thresholds{High: 80, Low: 60}, TestFiles: buildTestFiles(result)}
	mutants := make([]mutant, len(result.Mutants))
	for index, each := range result.Mutants {
		mapped := mutant{
			ID:           each.ID,
			MutatorName:  each.MutatorName,
			Replacement:  each.Replacement,
			Status:       each.Status,
			StatusReason: each.StatusReason,
			Location: location{
				Start: position{Line: each.Location.Start.Line, Column: each.Location.Start.Column},
				End:   position{Line: each.Location.End.Line, Column: each.Location.End.Column},
			},
		}
		if attribution := each.Attribution; attribution != nil {
			mapped.CoveredBy = attribution.CoveredBy
			mapped.KilledBy = attribution.KilledBy
			mapped.TestsCompleted = attribution.TestsCompleted
		}
		mutants[index] = mapped
	}
	doc.Files = map[string]file{result.SourceFile + ".cls": {Language: "java", Source: result.SourceFileContent, Mutants: mutants}}
	return doc
}

// buildTestFiles lists, for each test class of the run, the tests that
// covered a mutant.  It is nil when no mutant has covering tests, which is
// the case in a dry run: the page then shows no test view.
func buildTestFiles(result *service.Result) testFiles {
	observed := service.NewTestSet()
	for _, each := range result.Mutants {
		if each.Attribution != nil {
			for _, id := range each.Attribution.CoveredBy {
				observed.Add(id)
			}
		}
	}
	if observed.Len() == 0 {
		return nil
	}
	sorted := observed.Sorted()
	var files testFiles
	positions := map[string]int{}
	for _, className := range result.TestFiles {
		tests := []test{}
		for _, id := range sorted {
			if strings.EqualFold(service.TestClassOf(id), className) {
				tests = append(tests, test{ID: id, Name: id})
			}
		}
		if position, ok := positions[className]; ok {
			files[position].tests = tests
			continue
		}
		positions[className] = len(files)
		files = append(files, testFile{name: className, tests: tests})
	}
	if files == nil {
		files = testFiles{}
	}
	return files
}

// MarshalJSON writes the keys in the order upstream writes them.
func (d document) MarshalJSON() ([]byte, error) {
	var out bytes.Buffer
	out.WriteString(`{"schemaVersion":`)
	if err := encode(&out, d.SchemaVersion); err != nil {
		return nil, err
	}
	out.WriteString(`,"config":{},"thresholds":`)
	if err := encode(&out, d.Thresholds); err != nil {
		return nil, err
	}
	out.WriteString(`,"files":`)
	if err := encode(&out, d.Files); err != nil {
		return nil, err
	}
	if d.TestFiles != nil {
		out.WriteString(`,"testFiles":`)
		if err := encode(&out, d.TestFiles); err != nil {
			return nil, err
		}
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}

// Generate writes index.html in outputDir.  The directory must exist and
// must be the working directory or inside it, also after symbolic links
// are followed.
func Generate(result *service.Result, outputDir string) error {
	resolved, err := resolveSafeOutputDir(outputDir)
	if err != nil {
		return err
	}
	if err := assertRealPathWithinCwd(resolved, outputDir); err != nil {
		return err
	}
	page, err := HTML(result)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(resolved, "index.html"), []byte(page), 0o644)
}

func within(path, directory string) bool {
	return path == directory || strings.HasPrefix(path, directory+string(filepath.Separator))
}

func resolveSafeOutputDir(outputDir string) (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	resolved, err := filepath.Abs(outputDir)
	if err != nil {
		return "", err
	}
	if !within(resolved, cwd) {
		return "", fmt.Errorf("Report directory '%s' resolves outside the current working directory (%s). Refusing to write reports outside the project root.", outputDir, cwd)
	}
	return resolved, nil
}

func assertRealPathWithinCwd(resolved, originalInput string) error {
	realDir, err := filepath.EvalSymlinks(resolved)
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	realCwd, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return err
	}
	if !within(realDir, realCwd) {
		return fmt.Errorf("Report directory '%s' dereferences to '%s', outside the current working directory (%s). Refusing to follow symlinks out of the project root.", originalInput, realDir, realCwd)
	}
	return nil
}

// JSON returns the report document of a result.
func JSON(result *service.Result) ([]byte, error) {
	return build(result).MarshalJSON()
}

var scriptEnd = regexp.MustCompile(`(?i)</script`)

// HTML returns the report page of a result.
func HTML(result *service.Result) (string, error) {
	data, err := build(result).MarshalJSON()
	if err != nil {
		return "", err
	}
	// Inside a script element a browser gives a meaning to "</", "<!--",
	// "-->" and "<script".  None can be written without "<" or ">", so
	// both are written as JSON escapes, which JSON.parse reads back.
	safeJSON := strings.NewReplacer("<", `\u003c`, ">", `\u003e`, "\u2028", `\u2028`, "\u2029", `\u2029`).Replace(string(data))
	safeBundle := scriptEnd.ReplaceAllStringFunc(elementsBundle, func(match string) string {
		return `<\` + match[1:]
	})
	return `<!DOCTYPE html>
  <html>
  <head>
    <meta charset="utf-8">
    <title>Mutation Testing Report</title>
    <script>` + safeBundle + `</script>
  </head>
  <body>
    <mutation-test-report-app titlePostfix="apex-mutation-testing">
      Your browser doesn't support <a href="https://caniuse.com/#search=custom%20elements">custom elements</a>.
      Please use a latest version of an evergreen browser (Firefox, Chrome, Safari, Opera, Edge, etc).
    </mutation-test-report-app>
    <script id="mutation-report-data" type="application/json">` + safeJSON + `</script>
    <script>
      const app = document.querySelector('mutation-test-report-app');
      app.report = JSON.parse(document.getElementById('mutation-report-data').textContent);
    </script>
  </body>
  </html>`, nil
}
