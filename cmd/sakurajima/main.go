package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"within.website/x"
	"within.website/x/cmd/sakurajima/internal/config"
	"within.website/x/cmd/sakurajima/internal/entrypoint"
	"within.website/x/cmd/sakurajima/internal/logging"
	"within.website/x/internal"
)

var (
	configFname = internal.CustomConfigFile("./sakurajima.hcl", "Configuration file (HCL), see docs")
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
		cfg, err := config.Load(*configFname)
		if err == nil {
			_, err = entrypoint.NewRouter(cfg, slogLevel)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("configuration valid (%d domains)\n", len(cfg.Domains))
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
