# apex-mutation-testing-plugin

A Go port of the [apex-mutation-testing](https://github.com/scolladon/apex-mutation-testing) Salesforce CLI plugin 1.8.0, built as a plugin for the sf-compatible mode of the [force CLI](https://github.com/ForceCLI/force). It provides one command:

| Command | What it does |
|---|---|
| `sf apex mutation test run` | Changes one Apex class in an org, one small change (a mutation) at a time, runs the tests that cover the changed line after each change, and reports which changes made a test fail. Writes an HTML report and prints the mutation score. |

The plugin is one executable and needs no Node.js. The flags, configuration file, messages, output, report and exit statuses are those of apex-mutation-testing; its documentation applies: <https://github.com/scolladon/apex-mutation-testing#readme>.

The command deploys changed versions of the class to the target org and deploys the original again at the end. Use a scratch org, a sandbox or a local server, not a production org. If the process is stopped before the end, the class in the org can be a changed version; deploy the original again.

## Install

```
sf plugins install apex-mutation-testing
```

`sf` here is the force CLI in sf-compatible mode (the `force` binary under the name `sf`, or `force --sf`). The name resolves to `ghcr.io/forcecli/sf-plugins/apex-mutation-testing:latest`.

To use a local build:

```
go build -o apex-mutation-testing .
sf plugins link ./apex-mutation-testing
```

## The Target Org

The command works on an org. The force CLI resolves `--target-org` (or the default org) and `--api-version`, and passes the instance URL and an access token to the plugin in the `SF_PLUGIN_*` environment variables described in force's `docs/sf-plugins.md`. The plugin accepts both flags and does not read them itself. Run directly, without those variables, the command reports `No default environment found.`

`sf apex mutation test run --help` needs no org with force v1.20.0 or later. Earlier versions resolve the org before they start the plugin, also for `--help`, so there the help needs a default org or `--target-org`.

The org can be a local [aer](https://aertest.com) server, as upstream's README describes:

```
aer server force-app/
sf org login web --instance-url http://127.0.0.1:8080 --alias aer-local
sf apex mutation test run --target-org aer-local --apex-class MyClass --test-class MyClassTest
```

## Usage

```
sf apex mutation test run --apex-class MyClass --test-class MyClassTest
sf apex mutation test run --apex-class MyClass --test-class MyClassTest,MyClassTest2 --test-suite MySuite
sf apex mutation test run --apex-class MyClass --test-class MyClassTest --dry-run
sf apex mutation test run --apex-class MyClass --test-class MyClassTest --mutation-grouping --threshold 80
sf apex mutation test run --apex-class MyClass --test-class MyClassTest --lines 10-25 42 --skip-patterns 'System\.debug'
```

| Flag | Meaning |
|---|---|
| `-c`, `--apex-class` | Required. Name of the class to mutate. |
| `-t`, `--test-class` | Test classes to run. Repeat the flag, give several values after it, or give a comma-delimited list. |
| `--test-suite` | Apex test suites whose member classes are added to the test classes. Suite names are case-sensitive. At least one of `--test-class` and `--test-suite` is required. |
| `-r`, `--report-dir` | Existing directory, inside the working directory, that receives `index.html`. Default `mutations`. A directory that does not exist is reported before the org is used. |
| `-d`, `--dry-run` | Deploys the original class once, runs the tests once for coverage, and lists the mutations without deploying any of them. |
| `--include-mutators`, `--exclude-mutators` | Mutator names to use, or to leave out. The two cannot be combined. |
| `--include-test-methods`, `--exclude-test-methods` | Test methods to use, or to leave out. `method` names that method in every test class, `Class.method` in one class. The two cannot be combined. |
| `--threshold` | Integer from 0 to 100. The command fails with `ThresholdNotMetError` and exit status 1 when the score is lower. |
| `-s`, `--skip-patterns` | RE2 regular expressions. A source line that one of them matches is not mutated. |
| `-l`, `--lines` | Lines (`42`) and line ranges (`1-10`) to mutate. Other lines are not mutated. |
| `--config-file` | Path of the configuration file. Default `.mutation-testing.json` in the working directory, when it exists. |
| `--mutation-grouping` | Deploys mutations together when no test covers two of them, which needs fewer deployments and test runs. When a group cannot be evaluated together, for example because it does not compile, each of its mutations is deployed alone. |
| `-o`, `--target-org`, `--api-version` | Read by the force CLI. |
| `--json` | Prints `{"status": 0, "result": {"score": <number>}, "warnings": [...]}` and nothing else. `score` is `null` on a dry run. |

A test class that does not exist, is not accessible, does not compile or covers no line of the class is named in a warning and left out. The command fails with `NoUsableTestClassError` when none remains.

The configuration file holds the same options. A flag given on the command line replaces the value of the file.

```json
{
  "mutators": { "include": ["ArithmeticOperator", "BoundaryCondition"] },
  "testMethods": { "exclude": ["slowIntegrationTest"] },
  "threshold": 80,
  "skipPatterns": ["System\\.debug"],
  "lines": ["1-10", "42"],
  "mutationGrouping": true
}
```

Mutator names: `ArgumentPropagation`, `ArithmeticOperator`, `ArithmeticOperatorDeletion`, `BitwiseOperator`, `BoundaryCondition`, `ConstructorCall`, `EmptyReturn`, `EqualityCondition`, `ExperimentalSwitch`, `FalseReturn`, `Increment`, `InlineConstant`, `InvertNegatives`, `LogicalOperator`, `LogicalOperatorDeletion`, `MemberVariable`, `NakedReceiver`, `Negation`, `NonVoidMethodCall`, `NullReturn`, `RemoveConditionals`, `RemoveIncrements`, `Switch`, `TrueReturn`, `UnaryOperatorInsertion`, `VoidMethodCall`. Upstream's README describes each.

Each mutant in the report has one status:

| Status | Meaning |
|---|---|
| `Killed` | A test failed with the mutation deployed. |
| `Survived` | Every test that covers the line passed with the mutation deployed. |
| `CompileError` | The org refused the mutated class. |
| `RuntimeError` | The deployment or the test run failed for another reason, such as a network error. |
| `Pending` | Dry run: the mutation was not evaluated. |

Score = (`Killed` + `RuntimeError`) / (`Killed` + `RuntimeError` + `Survived` + `NoCoverage`) × 100. `CompileError` mutants are not counted. The score is 0 when no mutant is counted.

Exit status: 0 on success; 1 when the command reported an error, including a score below the threshold; 2 for an unknown or malformed flag.

## Parity With Upstream

| Package | Ported from | How it was checked |
|---|---|---|
| `mutator` | `src/mutator/` | The 215 cases of upstream's 27 integration test files (`test/integration`), transcribed. They compare the mutations found in Apex source, so they also compare the parse trees of the two grammars for that source. |
| `apextype` | `src/type/` | 191 cases transcribed from upstream's unit tests. |
| `service` | `src/service/`, `src/port/` | Upstream's unit tests for grouping, exact coloring, configuration, coverage, skipped-class messages, perimeter and mutant generation, transcribed (304 cases); tests of the whole run against a scripted test bed, including the order of spinner and progress calls of upstream's `mutationTestingService.uiSequence.test.ts`. |
| `org` | `src/adapter/org/`, and the parts of `@salesforce/apex-node` 9.0.3 upstream calls | Tests against an in-memory org (`sfapi/sfapitest`). |
| `report` | `src/reporter/` | The data of upstream's end-to-end report (`test/e2e/index.html`) is read and written again byte for byte. |
| `cmd` | `src/commands/apex/mutation/test/run.ts` | Tests against the in-memory org: flag errors, output, `--json`, threshold, and a run over upstream's fixture class whose 57 mutants must equal those of upstream's end-to-end report in id, mutator name, replacement, location and covering tests. |

The command was also run through `force --sf` against a local test server (`aer server`) holding upstream's fixture classes, with `--test-class MutationTest --test-suite MutationSuite --mutation-grouping`. The report had the same 57 mutants as upstream's end-to-end report, with the same ids, locations, replacements, covering tests and statuses (48 `Survived`, 7 `CompileError`, 2 `Killed`), the same grouping line (51 groups) and the same score (4%). The 7 compile error texts differ: they are written by the server. The class body on the server after the run equalled the body before it.

Known differences:

| Area | apex-mutation-testing | This port |
|---|---|---|
| Apex parser | `apex-parser` 2.17.0 | The grammar of `github.com/octoberswimmer/apexfmt` 0.72.0. All transcribed cases give the same mutations; source that the two grammars parse differently can give different mutations. |
| Skip patterns | `re2js` | Go's `regexp` package, which has the same syntax. The text of the error for an invalid pattern is Go's. |
| Columns and offsets | Counted in UTF-16 code units | Counted in code points. They differ on a line with a character outside the Basic Multilingual Plane before the mutation. |
| Test runs | Through `@salesforce/apex-node` | The same Tooling API requests, made directly. The port does not query `ApexOrgWideCoverage`, reads the highest API version of the org once, does not read the summary of a test run a second time, and reports an error when an asynchronous run has not ended after 4 hours. |
| Queries before the run | The class-existence query and the test-class query run at the same time | They run one after the other. |
| Dependency query | jsforce `find`, which selects every field of `MetadataComponentDependency` | One query that selects the two fields the plugin reads, and reads every page of the result. |
| Configuration file | A value of the wrong type (for example a string for `threshold`) is kept as it is | The file is refused with Go's JSON error. |
| File-system and JSON syntax errors | Node's texts | Go's texts. |
| `--flags-dir` | Read by the sf CLI | Not supported. |
| Default `--report-dir` | Not checked before the run. When `mutations` does not exist, the command fails after the run, when the report is written. | Checked before the run, like a directory given on the command line: `No directory found at mutations`, exit status 2. |
| `--help` | Layout of the sf CLI | The same sections and texts; line breaks can differ. |
| Progress bar when stderr is not a terminal | A line on a timer | A line when the progress changes, at most one every 2 seconds. |
| Progress bar in a terminal | Wraps when longer than the terminal is wide | Cut to the width of the terminal. |

Not checked against a real Salesforce org: every test ran against the in-memory org or the local test server. Upstream itself could not be run on the machine where the port was written, so the flag error texts were taken from the source of `@oclif/core` and not compared with a run.

## Development

```
go work init . ../force     # optional; go.work is not committed
go test ./...
go test -short ./...        # leaves out the test that builds the executable
```

`go.mod` requires `github.com/ForceCLI/force` for the `sfplugin` package, which defines the plugin protocol.

`sfapi` is the Salesforce API client (Tooling queries, record changes, describes, test runs) and `sfapi/sfapitest` an in-memory org for tests. `messages/` holds upstream's message file, which the command reads for its texts. `report/mutation-test-elements.js` is the report viewer of mutation-testing-elements 3.9.0, compiled into the executable. `testdata/` holds upstream's fixture classes and the data of its end-to-end report. `PORT_CHECKLIST.md` records the decisions and the open items of the port.

## Publishing

`.github/workflows/publish.yml` builds the executables for Linux, macOS and Windows on amd64 and arm64 when a tag `v*` is pushed, and publishes them to `ghcr.io/forcecli/sf-plugins/apex-mutation-testing` with `force --sf plugins publish`. Tags have the form `v1.8.0-force.<n>`. The workflow has not been run.

## License

MIT, as apex-mutation-testing; see `LICENSE` and `LICENSE-apex-mutation-testing`. `THIRD_PARTY_NOTICES.md` lists the bundled report viewer (Apache-2.0) and the other projects whose code or behavior the plugin contains.
