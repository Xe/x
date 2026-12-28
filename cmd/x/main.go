package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/google/subcommands"

	"within.website/x/cmd/x/cmd/ai"
	"within.website/x/cmd/x/cmd/grpchc"
	"within.website/x/cmd/x/cmd/importer/chatgpt"
	"within.website/x/cmd/x/cmd/importer/deepseek"
	"within.website/x/cmd/x/cmd/mi"
	"within.website/x/cmd/x/cmd/xev"
	"within.website/x/internal"
	"within.website/x/internal/configmigration"
)

func main() {
	subcommands.Register(configCommand{}, "")
	subcommands.Register(subcommands.HelpCommand(), "")
	subcommands.Register(subcommands.FlagsCommand(), "")
	subcommands.Register(subcommands.CommandsCommand(), "")

	subcommands.Register(&grpchc.GRPCHealth{}, "grpc")

	subcommands.Register(&ai.AddProviderCmd{}, "ai")
	subcommands.Register(&ai.ListModelsCmd{}, "ai")
	subcommands.Register(&chatgpt.ImportCmd{}, "ai")
	subcommands.Register(&deepseek.ImportCmd{}, "ai")

	// Switch tracker commands
	subcommands.Register(&mi.ListSwitches{}, "switch-tracker")
	subcommands.Register(&mi.Switch{}, "switch-tracker")
	subcommands.Register(&mi.WhoIsFront{}, "switch-tracker")

	// Xev decision API
	subcommands.Register(&xev.Pick{}, "xev")
	subcommands.Register(&xev.Noul{}, "xev")
	subcommands.Register(&xev.Score{}, "xev")

	// // Events
	// subcommands.Register(&miListEvents{}, "events")
	// subcommands.Register(&miAddEvent{}, "events")
	// subcommands.Register(&miRemoveEvent{}, "events")

	internal.HandleStartup()
	ctx := context.Background()

	os.Exit(int(subcommands.Execute(ctx)))
}

type configCommand struct{}

func (configCommand) Name() string           { return "config" }
func (configCommand) Synopsis() string       { return "Migrate confyg or dotenv to HCL" }
func (configCommand) Usage() string          { return "x config migrate <file.config|file.env>\n" }
func (configCommand) SetFlags(*flag.FlagSet) {}
func (c configCommand) Execute(_ context.Context, f *flag.FlagSet, _ ...any) subcommands.ExitStatus {
	if f.NArg() != 2 || f.Arg(0) != "migrate" {
		fmt.Fprint(os.Stderr, c.Usage())
		return subcommands.ExitUsageError
	}
	if err := configmigration.Migrate(f.Arg(1)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return subcommands.ExitFailure
	}
	return subcommands.ExitSuccess
}
