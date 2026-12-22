package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/term"

	"within.website/x"
	"within.website/x/cmd/sakurajima/internal/config"
	"within.website/x/cmd/sakurajima/internal/entrypoint"
	"within.website/x/cmd/sakurajima/internal/logging"
	"within.website/x/internal"
)

var (
	configFname = internal.CustomConfigFile("./sakurajima.hcl", "Configuration file (HCL or JSON), see docs")
	versionFlag = flag.Bool("version", false, "if true, show version information then quit")
	checkFlag   = flag.Bool("check", false, "validate configuration and exit")
)

func main() {
	internal.HandleStartup()
	slogLevel := flag.Lookup("slog-level").Value.String()

	if *versionFlag {
		fmt.Println("Sakurajima", x.Version)
		return
	}

	slog.SetDefault(logging.InitSlog(slogLevel))
	if *checkFlag {
		result := config.Load(*configFname)
		if err := result.WriteDiagnostics(os.Stderr, term.IsTerminal(int(os.Stderr.Fd()))); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if result.Diagnostics.HasErrors() {
			os.Exit(1)
		}
		if _, err := entrypoint.NewRouter(result.Config, slogLevel); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("configuration valid (%d domains)\n", len(result.Config.Domains))
		return
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := entrypoint.Main(ctx, entrypoint.Options{
		ConfigFname: *configFname,
		LogLevel:    slogLevel,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}
