// Package cmd is the command line of the apex-mutation-testing plugin: the
// flags of the "apex mutation test run" command, its output in the format
// of the Salesforce CLI and its exit status.  It is a port of the command
// of apex-mutation-testing 1.8.0.
package cmd

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/pflag"

	"github.com/ForceCLI/force/sfplugin"

	"github.com/ForceCLI/apex-mutation-testing-plugin/messages"
	"github.com/ForceCLI/apex-mutation-testing-plugin/service"
	"github.com/ForceCLI/apex-mutation-testing-plugin/sfapi"
)

// Version is the version of the plugin.  It follows the version of
// apex-mutation-testing whose behavior it reproduces.
var Version = "1.8.0"

const (
	commandID = "apex mutation test run"
	// className is the name sf reports as the command name in errors.
	className = "ApexMutationTest"
)

// commandError is an error printed in the format of sf.
type commandError struct {
	name     string
	message  string
	exitCode int
}

func (e *commandError) Error() string { return e.message }

// usageError is the error of a flag that is missing or malformed.
func usageError(message string) error {
	return &commandError{name: "Error", message: message + "\nSee more help with --help", exitCode: 2}
}

// connect returns the connection to the target org.  Tests replace it.
var connect = func() (sfapi.Conn, error) {
	org, ok := sfplugin.OrgFromEnv()
	if !ok {
		return nil, &commandError{name: "SfError", message: "No default environment found. Use -o or --target-org to specify an environment.", exitCode: 1}
	}
	return sfapi.NewClient(org.InstanceURL, org.AccessToken, org.APIVersion), nil
}

// Manifest returns the plugin manifest.
func Manifest() sfplugin.Manifest {
	return sfplugin.Manifest{
		Name:     "apex-mutation-testing",
		Version:  Version,
		Protocol: sfplugin.ProtocolVersion,
		Commands: []sfplugin.Command{
			{ID: commandID, Summary: messages.Load().Get("summary"), Org: sfplugin.OrgRequired},
		},
		Topics: []sfplugin.Topic{
			{ID: "apex mutation", Summary: "Commands for mutation testing of Apex classes."},
			{ID: "apex mutation test", Summary: "Commands that run mutation testing of Apex classes."},
		},
	}
}

// matchCommand returns the arguments after the words of the command,
// written with spaces or with colons.
func matchCommand(args []string) ([]string, bool) {
	if len(args) > 0 && strings.Contains(args[0], ":") && !strings.HasPrefix(args[0], "-") {
		args = append(strings.Split(args[0], ":"), args[1:]...)
	}
	words := strings.Fields(commandID)
	if len(args) < len(words) || strings.Join(args[:len(words)], " ") != commandID {
		return args, false
	}
	return args[len(words):], true
}

func hasJSONFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if arg == "--json" || arg == "--json=true" {
			return true
		}
	}
	return false
}

func usage(flags *pflag.FlagSet) string {
	m := messages.Load()
	binName := sfplugin.BinName()
	var out strings.Builder
	out.WriteString(m.Get("summary") + "\n\n")
	out.WriteString("USAGE\n  $ " + binName + " " + commandID + " [flags]\n\n")
	out.WriteString("FLAGS\n" + flagHelp(flags, func(flag *pflag.Flag) bool { return flag.Name != "json" && flag.Name != "help" }) + "\n")
	out.WriteString("GLOBAL FLAGS\n" + flagHelp(flags, func(flag *pflag.Flag) bool { return flag.Name == "json" }) + "\n")
	out.WriteString("DESCRIPTION\n")
	for _, line := range strings.Split(m.Get("description"), "\n") {
		out.WriteString(strings.TrimRight("  "+line, " ") + "\n")
	}
	out.WriteString("\nEXAMPLES\n")
	for _, example := range m.List("examples") {
		example = strings.ReplaceAll(example, "<%= config.bin %>", binName)
		example = strings.ReplaceAll(example, "<%= command.id %>", commandID)
		lines := strings.Split(example, "\n")
		out.WriteString("  " + lines[0] + "\n\n")
		for _, line := range lines[1:] {
			out.WriteString("    $ " + line + "\n")
		}
		out.WriteString("\n")
	}
	return out.String()
}

// describeError returns the name sf reports for an error, its message and
// the exit status.
func describeError(err error) (name, message string, exitCode int) {
	var commandErr *commandError
	if errors.As(err, &commandErr) {
		return commandErr.name, commandErr.message, commandErr.exitCode
	}
	var named *service.NamedError
	if errors.As(err, &named) {
		return named.Name, named.Message, 1
	}
	return "Error", err.Error(), 1
}

// Run executes the command the arguments name and returns the exit status:
// 0 when the command succeeded, 1 when it reported an error or the score
// is below the threshold, 2 for an unknown or malformed flag.
func Run(args []string, out, errOut io.Writer) int {
	rest, found := matchCommand(args)
	jsonOutput := hasJSONFlag(args)
	fail := func(name, message string, exitCode int, warnings []string) int {
		if jsonOutput {
			sfplugin.WriteError(out, name, message, exitCode, className, warnings)
		} else {
			label := name
			if label == "" || label == "Error" || label == "SfError" {
				label = fmt.Sprint(exitCode)
			}
			fmt.Fprintf(errOut, "Error (%s): %s\n", label, message)
		}
		return exitCode
	}
	if !found {
		words := strings.Join(args, " ")
		if index := strings.Index(words, " -"); index >= 0 {
			words = words[:index]
		}
		return fail("Error", fmt.Sprintf("%q is not a command of the apex-mutation-testing plugin.", words), 2, nil)
	}
	flags := defineFlags()
	help := flags.Lookup("help")
	if err := flags.Parse(expandMultiple(rest, flags)); err != nil {
		return fail("Error", parseErrorText(err, flags)+"\nSee more help with --help", 2, nil)
	}
	if help.Changed {
		fmt.Fprint(out, usage(flags))
		return 0
	}
	if extra := flags.Args(); len(extra) > 0 {
		plural := ""
		if len(extra) > 1 {
			plural = "s"
		}
		return fail("Error", fmt.Sprintf("Unexpected argument%s: %s\nSee more help with --help", plural, strings.Join(extra, ", ")), 2, nil)
	}
	run := &invocation{flags: flags, ui: newUI(out, errOut, jsonOutput)}
	result, err := run.execute()
	if err != nil {
		run.ui.stopWithError()
		name, message, exitCode := describeError(err)
		return fail(name, message, exitCode, run.warnings)
	}
	if jsonOutput {
		sfplugin.WriteResult(out, 0, result, run.warnings)
	}
	return 0
}
