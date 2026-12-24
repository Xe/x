// Command within.website is the vanity import server for https://within.website.
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/a-h/templ"
	"go.jetpack.io/tyson"
	"within.website/x/internal"
	"within.website/x/internal/configmigration"
	"within.website/x/web/vanity"
	"within.website/x/xess"
)

var (
	domain      = flag.String("domain", "within.website", "domain this is run on")
	port        = flag.String("port", "2134", "HTTP port to listen on")
	reposConfig = flag.String("repos-config", "./config.hcl", "repository HCL file")
	tysonConfig = flag.String("tyson-config", "", "deprecated alias for -repos-config")
)

type repositoryFile struct {
	Repos []Repo `hcl:"repo,block"`
}
type Repo struct {
	Kind        string `json:"kind" hcl:"kind"`
	Domain      string `json:"domain" hcl:"domain"`
	User        string `json:"user" hcl:"user"`
	Repo        string `json:"repo" hcl:"repo,label"`
	Description string `json:"description" hcl:"description"`
}

func (r Repo) URL() string {
	return fmt.Sprintf("https://%s/%s/%s", r.Domain, r.User, r.Repo)
}

func (r Repo) GodocURL() string {
	return fmt.Sprintf("https://pkg.go.dev/within.website/%s", r.Repo)
}

func (r Repo) GodocBadge() string {
	return fmt.Sprintf("https://pkg.go.dev/badge/within.website/%s.svg", r.Repo)
}

func (r Repo) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("kind", r.Kind),
		slog.String("domain", r.Domain),
		slog.String("user", r.User),
		slog.String("repo", r.Repo),
	)
}

func (r Repo) RegisterHandlers(mux *http.ServeMux, lg *slog.Logger) {
	switch r.Kind {
	case "gitea":
		mux.Handle("/"+r.Repo, vanity.GogsHandler(*domain+"/"+r.Repo, r.Domain, r.User, r.Repo, "https"))
		mux.Handle("/"+r.Repo+"/", vanity.GogsHandler(*domain+"/"+r.Repo, r.Domain, r.User, r.Repo, "https"))
	case "github":
		mux.Handle("/"+r.Repo, vanity.GitHubHandler(*domain+"/"+r.Repo, r.User, r.Repo, "https"))
		mux.Handle("/"+r.Repo+"/", vanity.GitHubHandler(*domain+"/"+r.Repo, r.User, r.Repo, "https"))
	}
	lg.Debug("registered repo handler", "repo", r)
}

//go:generate go tool templ generate

func main() {
	internal.HandleStartup()

	if *tysonConfig != "" && *reposConfig == "./config.hcl" {
		*reposConfig = *tysonConfig
	}
	path, old := configmigration.Paths(*reposConfig, ".ts")
	lg := slog.Default().With("domain", *domain, "configPath", path)

	cfg, err := configmigration.Load(path, old, func(name string, v *repositoryFile) error { return tyson.Unmarshal(name, &v.Repos) })
	repos := cfg.Repos
	if err != nil {
		lg.Error("can't unmarshal config", "err", err)
		os.Exit(1)
	}

	mux := http.NewServeMux()

	for _, repo := range repos {
		repo.RegisterHandlers(mux, lg)
	}

	xess.Mount(mux)

	mux.Handle("/{$}", templ.Handler(
		xess.Base(
			"within.website Go packages",
			nil,
			nil,
			Index(repos),
			footer(),
		),
	))

	mux.Handle("/", templ.Handler(
		xess.Simple("Not found", NotFound()),
		templ.WithStatus(http.StatusNotFound)),
	)

	mux.Handle("/.x.botinfo", templ.Handler(
		xess.Simple("x repo bots", BotInfo()),
	))

	lg.Info("listening", "port", *port)
	http.ListenAndServe(":"+*port, mux)
}
