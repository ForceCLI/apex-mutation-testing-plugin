package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/apex-mutation-testing-plugin/service"
)

func sampleResult() *service.Result {
	return &service.Result{
		SourceFile:        "Calc",
		SourceFileContent: "public class Calc {\n  Integer add(Integer a, Integer b) { return a + b; }\n}",
		TestFiles:         []string{"CalcTest", "OtherTest", "Unused"},
		Mutants: []service.Mutant{
			{
				ID: "Calc-2-49-17-1700000000000", MutatorName: "ArithmeticOperatorMutator", Status: service.StatusKilled, Replacement: "-", Original: "+",
				Attribution: &service.Attribution{CoveredBy: []string{"CalcTest.adds", "otherTest.sums"}, KilledBy: []string{"CalcTest.adds"}, TestsCompleted: 2},
				Location:    service.Location{Start: service.Position{Line: 2, Column: 50}, End: service.Position{Line: 2, Column: 51}},
			},
			{
				ID: "Calc-2-40-13-1700000000000", MutatorName: "NullReturnMutator", Status: service.StatusSurvived, Replacement: "null", Original: "a + b",
				Attribution: &service.Attribution{CoveredBy: []string{"CalcTest.adds", "CalcTest.Zeros"}, KilledBy: []string{}, TestsCompleted: 2},
				Location:    service.Location{Start: service.Position{Line: 2, Column: 48}, End: service.Position{Line: 2, Column: 53}},
			},
			{
				ID: "Calc-2-40-13-1700000000001", MutatorName: "EmptyReturnMutator", Status: service.StatusCompileError, StatusReason: "Deployment failed:\n[Calc:2:1] no", Replacement: "0",
				Location: service.Location{Start: service.Position{Line: 2, Column: 48}, End: service.Position{Line: 2, Column: 53}},
			},
		},
	}
}

func TestJSONHasTheKeysOfUpstreamInItsOrder(t *testing.T) {
	data, err := JSON(sampleResult())
	if err != nil {
		t.Fatal(err)
	}
	want := `{"schemaVersion":"2.0.0","config":{},"thresholds":{"high":80,"low":60},"files":{"Calc.cls":{"language":"java","source":"public class Calc {\n  Integer add(Integer a, Integer b) { return a + b; }\n}","mutants":[` +
		`{"id":"Calc-2-49-17-1700000000000","mutatorName":"ArithmeticOperatorMutator","replacement":"-","status":"Killed","static":false,"coveredBy":["CalcTest.adds","otherTest.sums"],"killedBy":["CalcTest.adds"],"testsCompleted":2,"location":{"start":{"line":2,"column":50},"end":{"line":2,"column":51}}},` +
		`{"id":"Calc-2-40-13-1700000000000","mutatorName":"NullReturnMutator","replacement":"null","status":"Survived","static":false,"coveredBy":["CalcTest.adds","CalcTest.Zeros"],"testsCompleted":2,"location":{"start":{"line":2,"column":48},"end":{"line":2,"column":53}}},` +
		`{"id":"Calc-2-40-13-1700000000001","mutatorName":"EmptyReturnMutator","replacement":"0","status":"CompileError","statusReason":"Deployment failed:\n[Calc:2:1] no","static":false,"testsCompleted":0,"location":{"start":{"line":2,"column":48},"end":{"line":2,"column":53}}}]}},` +
		`"testFiles":{"CalcTest":{"tests":[{"id":"CalcTest.Zeros","name":"CalcTest.Zeros"},{"id":"CalcTest.adds","name":"CalcTest.adds"}]},"OtherTest":{"tests":[{"id":"otherTest.sums","name":"otherTest.sums"}]},"Unused":{"tests":[]}}}`
	if string(data) != want {
		t.Errorf("JSON =\n%s\nwant\n%s", data, want)
	}
}

func TestTestFilesAreOmittedWhenNoMutantHasCoveringTests(t *testing.T) {
	result := sampleResult()
	for index := range result.Mutants {
		result.Mutants[index].Attribution = nil
		result.Mutants[index].Status = service.StatusPending
	}
	data, err := JSON(result)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if _, present := document["testFiles"]; present {
		t.Errorf("testFiles is present: %s", data)
	}
	if strings.Contains(string(data), "coveredBy") || strings.Contains(string(data), "killedBy") {
		t.Errorf("a mutant without tests has test keys: %s", data)
	}
}

// The golden file is the report data of upstream's end-to-end test.  The
// test reads it into a result and writes it again: the output must equal
// the file, which shows that keys, their order and the number formats are
// those of upstream.
func TestJSONReproducesTheUpstreamGoldenReport(t *testing.T) {
	golden, err := os.ReadFile(filepath.Join("..", "testdata", "golden-report.json"))
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Files map[string]struct {
			Source  string `json:"source"`
			Mutants []struct {
				mutant
				CoveredBy []string `json:"coveredBy"`
				KilledBy  []string `json:"killedBy"`
			} `json:"mutants"`
		} `json:"files"`
	}
	if err := json.Unmarshal(golden, &document); err != nil {
		t.Fatal(err)
	}
	file := document.Files["Mutation.cls"]
	result := &service.Result{SourceFile: "Mutation", SourceFileContent: file.Source, TestFiles: []string{"MutationTest", "MutationBulkTest"}}
	for _, each := range file.Mutants {
		converted := service.Mutant{
			ID: each.ID, MutatorName: each.MutatorName, Status: each.Status, StatusReason: each.StatusReason, Replacement: each.Replacement,
			Location: service.Location{
				Start: service.Position{Line: each.Location.Start.Line, Column: each.Location.Start.Column},
				End:   service.Position{Line: each.Location.End.Line, Column: each.Location.End.Column},
			},
		}
		if each.CoveredBy != nil {
			converted.Attribution = &service.Attribution{CoveredBy: each.CoveredBy, KilledBy: each.KilledBy, TestsCompleted: each.TestsCompleted}
		}
		result.Mutants = append(result.Mutants, converted)
	}
	page, err := HTML(result)
	if err != nil {
		t.Fatal(err)
	}
	if island := dataIsland(t, page); island != strings.TrimSuffix(string(golden), "\n") {
		t.Errorf("the data of the page differs from the golden file")
	}
}

func dataIsland(t *testing.T, page string) string {
	t.Helper()
	const open = `<script id="mutation-report-data" type="application/json">`
	start := strings.Index(page, open)
	if start < 0 {
		t.Fatal("the page has no data element")
	}
	rest := page[start+len(open):]
	return rest[:strings.Index(rest, "</script>")]
}

func TestHTMLEscapesTheDataAndTheScript(t *testing.T) {
	result := sampleResult()
	result.SourceFileContent = "String s = '</script><!-- x --><script>alert(1)'; // a & b \u2028\u2029"
	page, err := HTML(result)
	if err != nil {
		t.Fatal(err)
	}
	island := dataIsland(t, page)
	if strings.ContainsAny(island, "<>\u2028\u2029") {
		t.Errorf("the data holds a character that must be escaped")
	}
	if !strings.Contains(island, `'\u003c/script\u003e\u003c!-- x --\u003e\u003cscript\u003ealert(1)'; // a & b \u2028\u2029`) {
		t.Errorf("unexpected escaping: %s", island)
	}
	var document struct {
		Files map[string]struct{ Source string }
	}
	if err := json.Unmarshal([]byte(island), &document); err != nil {
		t.Fatal(err)
	}
	if document.Files["Calc.cls"].Source != result.SourceFileContent {
		t.Errorf("the source does not survive the round trip")
	}

	if !strings.HasPrefix(page, "<!DOCTYPE html>\n  <html>\n  <head>\n    <meta charset=\"utf-8\">\n    <title>Mutation Testing Report</title>\n    <script>") {
		t.Errorf("unexpected start of the page: %q", page[:120])
	}
	if !strings.HasSuffix(page, "</script>\n    <script>\n      const app = document.querySelector('mutation-test-report-app');\n      app.report = JSON.parse(document.getElementById('mutation-report-data').textContent);\n    </script>\n  </body>\n  </html>") {
		t.Errorf("unexpected end of the page")
	}
	if !strings.Contains(page, `<mutation-test-report-app titlePostfix="apex-mutation-testing">`) {
		t.Errorf("the page has no report element")
	}
	// The page has three script elements: the bundle, the data and the
	// loader.  A "</script" inside the bundle would end the first early.
	if got := strings.Count(strings.ToLower(page), "</script"); got != 3 {
		t.Errorf("the page has %d script end tags, want 3", got)
	}
	if strings.Contains(strings.ToLower(elementsBundle), "</script") && !strings.Contains(page, `<\/script`) {
		t.Errorf("the script end tags of the bundle are not escaped")
	}
}

func TestGenerateWritesIndexHTML(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("reports", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Generate(sampleResult(), "reports"); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join("reports", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	want, _ := HTML(sampleResult())
	if string(content) != want {
		t.Errorf("the file differs from the page")
	}
	if err := Generate(sampleResult(), "."); err != nil {
		t.Errorf("the working directory is refused: %v", err)
	}
}

func TestGenerateRefusesADirectoryOutsideTheWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	work := filepath.Join(root, "work")
	outside := filepath.Join(root, "outside")
	sibling := filepath.Join(root, "work-other")
	for _, dir := range []string{work, outside, sibling} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(work)
	for _, dir := range []string{"../outside", outside, "../work-other"} {
		err := Generate(sampleResult(), dir)
		want := "Report directory '" + dir + "' resolves outside the current working directory (" + work + "). Refusing to write reports outside the project root."
		if err == nil || err.Error() != want {
			t.Errorf("Generate(%q): err = %v", dir, err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(work, "link")); err != nil {
		t.Skip("symbolic links are not available: " + err.Error())
	}
	err := Generate(sampleResult(), "link")
	want := "Report directory 'link' dereferences to '" + outside + "', outside the current working directory (" + work + "). Refusing to follow symlinks out of the project root."
	if err == nil || err.Error() != want {
		t.Errorf("symbolic link: err = %v", err)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Errorf("a file was written outside the working directory")
	}
}

func TestGenerateFailsWhenTheDirectoryDoesNotExist(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := Generate(sampleResult(), "missing"); err == nil {
		t.Errorf("no error for a directory that does not exist")
	}
	if _, err := os.Stat("missing"); err == nil {
		t.Errorf("the directory was created")
	}
}

func TestBuildTestFilesKeepsThePerimeterOrder(t *testing.T) {
	files := buildTestFiles(sampleResult())
	var names []string
	for _, each := range files {
		names = append(names, each.name)
	}
	if !reflect.DeepEqual(names, []string{"CalcTest", "OtherTest", "Unused"}) {
		t.Errorf("names = %v", names)
	}
}
