package entrypoint

import (
	"context"
	"errors"
	"log/slog"

	"github.com/hashicorp/hcl/v2"
	"within.website/x/cmd/sakurajima/internal/config"
)

var errInvalidConfig = errors.New("invalid configuration")

func loadServiceConfig(path string, logger *slog.Logger) (config.Toplevel, error) {
	result := config.LoadService(path)
	for _, d := range result.Diagnostics {
		level := slog.LevelError
		if d.Severity == hcl.DiagWarning {
			level = slog.LevelWarn
		}
		file := path
		var attrs []slog.Attr
		if d.Subject != nil {
			file = d.Subject.Filename
			attrs = append(attrs, slog.Int("line", d.Subject.Start.Line), slog.Int("column", d.Subject.Start.Column))
		}
		// Parser and CEL errors can echo credentials. Only -check displays source text.
		detail := "Run sakurajima -check for details."
		switch d.Summary {
		case "Failed to read file", "Failed to read domain directory", "Unsupported configuration file format",
			"Missing global autocert block", "Missing autocert storage", "Conflicting autocert storage",
			"Invalid cache directory", "Missing S3 bucket", "Invalid log rotation setting",
			config.InvalidTLSVerification, config.InvalidMissingTLSBlock, config.InvalidMaxHeaderCount:
			detail = d.Detail
		case config.InvalidURL:
			detail = "Check the upstream URL scheme and host or Unix socket path."
		case config.InvalidListener:
			detail = "Use a host:port address for the listener."
		case config.InvalidDuration:
			detail = "Use a positive duration such as 5s."
		case config.InvalidByteSize:
			detail = "Use a positive byte count or a size such as 10MB."
		}
		attrs = append(attrs, slog.String("filename", file), slog.String("detail", detail))
		logger.LogAttrs(context.Background(), level, d.Summary, attrs...)
	}
	if result.Diagnostics.HasErrors() {
		return config.Toplevel{}, errInvalidConfig
	}
	return result.Config, nil
}
