# Third-Party Notices

## Ported Projects

This plugin is a Go port of the following projects. The ported code keeps the license of the project it was ported from.

| Project | Version | License | Copyright | Ported into |
|---|---|---|---|---|
| [apex-mutation-testing](https://github.com/scolladon/apex-mutation-testing) | 1.8.0 | MIT ([text](LICENSE-apex-mutation-testing)) | Sebastien Colladon | `cmd/`, `service/`, `org/`, `mutator/`, `apextype/`, `report/`, `messages/` (its message file, unchanged), `testdata/` (its test classes and the data of its end-to-end report) |
| [@salesforce/apex-node](https://github.com/forcedotcom/salesforcedx-apex): the requests, queries and result mapping of synchronous and asynchronous test runs and of code coverage | 9.0.3 | BSD-3-Clause ([text](LICENSE-apex-node)) | Salesforce, Inc. | `org/testrunner.go` |
| [@oclif/core](https://github.com/oclif/core): texts of flag errors, the spinner | 4.13.3 | MIT | Salesforce.com | `cmd/` |
| [@salesforce/sf-plugins-core](https://github.com/salesforcecli/sf-plugins-core): format of warnings, errors and the progress bar | 13.0.0 | Apache-2.0 | Salesforce, Inc. | `cmd/ui.go`, `cmd/base.go` |
| [cli-progress](https://github.com/npkgz/cli-progress): layout of the progress bar | 3.12.0 | MIT | Andi Dittrich | `cmd/ui.go` |

## Bundled File

`report/mutation-test-elements.js` is the file `dist/mutation-test-elements.js` of the npm package [mutation-testing-elements](https://github.com/stryker-mutator/mutation-testing-elements) 3.9.0, unchanged. It is compiled into the executable and written into each HTML report. License: Apache-2.0 ([text](LICENSE-mutation-testing-elements)).

## Go Modules

The executable contains these modules.

| Module | Version | License | Copyright |
|---|---|---|---|
| [github.com/ForceCLI/force](https://github.com/ForceCLI/force) (`sfplugin`) | 1.20.0 | MIT | salesforce.com, inc. |
| [github.com/octoberswimmer/apexfmt](https://github.com/octoberswimmer/apexfmt) (`parser`) | 0.72.0 | BSD-3-Clause | Terence Parr, Sam Harwell; Kevin Jones; FinancialForce.com, inc.; October Swimmer LLC |
| [github.com/antlr4-go/antlr/v4](https://github.com/antlr4-go/antlr) | 4.13.1 | BSD-3-Clause | The ANTLR Project |
| [github.com/spf13/pflag](https://github.com/spf13/pflag) | 1.1.0 | BSD-3-Clause | Alex Ogier; The Go Authors |
| [golang.org/x/term](https://pkg.go.dev/golang.org/x/term), [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys), [golang.org/x/exp](https://pkg.go.dev/golang.org/x/exp) | 0.48.0, 0.50.0, 0.0.0-20250103183323-7d7fa50e5329 | BSD-3-Clause | The Go Authors |
