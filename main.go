// apex-mutation-testing is a plugin for the sf-compatible mode of the
// force CLI.  It provides the "apex mutation test run" command, which
// measures how many changes to an Apex class its tests detect.
package main

import (
	"os"

	"github.com/ForceCLI/force/sfplugin"

	"github.com/ForceCLI/apex-mutation-testing-plugin/cmd"
)

func main() {
	sfplugin.Main(cmd.Manifest(), func(args []string) int {
		return cmd.Run(args, os.Stdout, os.Stderr)
	})
}
