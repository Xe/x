// Package internal centralizes a lot of other boring configuration and startup logic into a common place.
package internal

import (
	"flag"
	"fmt"
	"log"
	stdslog "log/slog"
	"os"
	"path/filepath"

	"github.com/posener/complete"
	"go4.org/legal"
	"within.website/x"
	"within.website/x/flagfolder"
	"within.website/x/internal/configmigration"
	"within.website/x/internal/flagenv"
	"within.website/x/internal/manpage"
	"within.website/x/internal/slog"

	// Debug routes
	_ "expvar"
	_ "net/http/pprof"
)

var (
	licenseShow = flag.Bool("license", false, "show software licenses?")
	config      = flag.String("config", configFileLocation(), "configuration file, if set (see flaghcl(5))")
	manpageGen  = flag.Bool("manpage", false, "generate a manpage template?")
)

func configFileLocation() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		//ln.Error(context.Background(), err, ln.Debug("can't read config dir"))
		return ""
	}

	dir = filepath.Join(dir, "within.website", "x")
	os.MkdirAll(dir, 0700)

	return filepath.Join(dir, filepath.Base(os.Args[0])+".hcl")
}

var customConfig bool

// CustomConfigFile reserves -config for a command that parses its own file
// format. Call it before HandleStartup to skip flaghcl for this command.
func CustomConfigFile(path, usage string) *string {
	customConfig = true
	*config = path
	f := flag.Lookup("config")
	f.DefValue, f.Usage = path, usage
	return config
}

// HandleStartup optionally shows all software licenses or other things.
// This always loads from the following configuration sources in the following
// order:
//
//   - command line flags (to get -config)
//   - environment variables
//   - any secrets mounted to /run/secrets
//   - configuration file (if -config is set)
//   - command line flags
//
// This is done this way to ensure that command line flags always are the deciding
// factor as an escape hatch, at the cost of potentially evaluating flags twice.
func HandleStartup() {
	flag.Parse()
	check := flag.Lookup("check")
	env, err := configmigration.ReadEnv(".env.hcl", ".env", check == nil || check.Value.String() != "true")
	if err != nil && !os.IsNotExist(err) {
		log.Fatal(err)
	}
	for k, v := range env {
		if _, ok := os.LookupEnv(k); !ok {
			if err := os.Setenv(k, v); err != nil {
				log.Fatal(err)
			}
		}
	}
	var cliConfig string
	explicit := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "config" {
			explicit = true
			cliConfig = *config
		}
	})
	flagenv.Parse()
	flagfolder.Parse()
	if explicit {
		*config = cliConfig
	}

	if !customConfig && *config != "" {
		if err := configmigration.Flags(*config, flag.CommandLine, !explicit && *config == flag.Lookup("config").DefValue); err != nil {
			log.Fatal(err)
		}
	}
	flag.Parse()
	slog.Init()

	if *licenseShow {
		fmt.Printf("Licenses for %v\n", os.Args)

		for _, li := range legal.Licenses() {
			fmt.Println(li)
			fmt.Println()
		}

		os.Exit(0)
	}

	if *manpageGen {
		manpage.Spew()
	}

	stdslog.Debug("starting up", "version", x.Version, "program", filepath.Base(os.Args[0]))
}

func HandleCompletion(args complete.Predictor, subcommands complete.Commands) {
	cmd := complete.Command{
		Flags: map[string]complete.Predictor{},
		Sub:   subcommands,
		Args:  args,
	}

	flag.CommandLine.VisitAll(func(fl *flag.Flag) {
		cmd.Flags["-"+fl.Name] = complete.PredictAnything

		if fl.DefValue == "true" || fl.DefValue == "false" {
			cmd.Flags["-"+fl.Name] = complete.PredictNothing
		}
	})

	if complete.New(filepath.Base(os.Args[0]), cmd).Run() {
		os.Exit(0)
	}
}
