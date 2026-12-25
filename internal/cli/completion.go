package cli

import (
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// commandName is what completion --name accepts. The name becomes part of
// function and variable names in a script that a shell runs, so nothing that
// a shell reads as syntax may get in.
var commandName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// completionShell is one shell that completion prints a script for.
type completionShell struct {
	name string
	// long says how to load the script; NAME stands for the command.
	long string
	gen  func(root *cobra.Command, w io.Writer, descriptions bool) error
}

var completionShells = []completionShell{
	{
		name: "bash",
		long: `Load it now:

	source <(NAME completion bash --name NAME)

Load it in every new shell (needs the bash-completion package):

	mkdir -p ~/.local/share/bash-completion/completions
	NAME completion bash --name NAME > ~/.local/share/bash-completion/completions/NAME`,
		gen: func(root *cobra.Command, w io.Writer, descriptions bool) error {
			return root.GenBashCompletionV2(w, descriptions)
		},
	},
	{
		name: "zsh",
		long: `Load it now, in a shell where compinit has run:

	source <(NAME completion zsh --name NAME)

Load it in every new shell:

	NAME completion zsh --name NAME > "${fpath[1]}/_NAME"`,
		gen: func(root *cobra.Command, w io.Writer, descriptions bool) error {
			if !descriptions {
				return root.GenZshCompletionNoDesc(w)
			}
			return root.GenZshCompletion(w)
		},
	},
	{
		name: "fish",
		long: `Load it now:

	NAME completion fish --name NAME | source

Load it in every new shell:

	NAME completion fish --name NAME > ~/.config/fish/completions/NAME.fish`,
		gen: func(root *cobra.Command, w io.Writer, descriptions bool) error {
			return root.GenFishCompletion(w, descriptions)
		},
	},
	{
		name: "powershell",
		long: `Load it now, or in every new shell by adding this line to your profile:

	NAME completion powershell --name NAME | Out-String | Invoke-Expression`,
		gen: func(root *cobra.Command, w io.Writer, descriptions bool) error {
			if !descriptions {
				return root.GenPowerShellCompletion(w)
			}
			return root.GenPowerShellCompletionWithDesc(w)
		},
	},
}

// addCompletionCmds adds `completion <shell>`. It takes the place of cobra's
// own completion command, which can only complete the root command's name.
func addCompletionCmds(root *cobra.Command) {
	group := groupCommand(root, "completion")
	group.Short = "Print the script that makes a shell complete commands"
	group.Long = group.Short + ", for pixopher or, with --name pxo, for pxo.\n" +
		"The Homebrew, deb, rpm and AUR packages install the scripts for both names."
	for _, sh := range completionShells {
		var name string
		var plain bool
		cmd := &cobra.Command{
			Use:     sh.name,
			Short:   "Print the completion script for " + sh.name,
			Long:    "Print the completion script for " + sh.name + ".\n\n" + strings.ReplaceAll(sh.long, "NAME", "pxo"),
			Example: "  pxo completion " + sh.name + " --name pxo",
			Args:    positionals(),
			RunE: func(cmd *cobra.Command, _ []string) error {
				if !commandName.MatchString(name) {
					return errs.New(errs.Usage, "--name %q is not a command name", name).
						WithHint("use letters, digits, - and _, as in --name pxo").WithArg("name")
				}
				// The script is for whatever the root command is called.
				root := cmd.Root()
				use := root.Use
				root.Use = name
				defer func() { root.Use = use }()
				if err := sh.gen(root, cmd.OutOrStdout(), !plain); err != nil {
					return &errs.Error{Code: errs.IO, Message: fmt.Sprintf("completion: %v", err)}
				}
				return nil
			},
		}
		cmd.Flags().StringVar(&name, "name", root.Name(), "the command to complete: pixopher, pxo or your own alias")
		cmd.Flags().BoolVar(&plain, "no-descriptions", false, "complete names without their descriptions")
		group.AddCommand(cmd)
	}
}
