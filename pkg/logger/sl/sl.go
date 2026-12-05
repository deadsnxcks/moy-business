package sl

import (
	"io"
	"log/slog"
	"os"
	"strings"

	"moy-business/pkg/logger/handlers/slogpretty"
)

const (
	EnvLocal = "local"
	EnvDev   = "dev"
	EnvProd  = "prod"
)

type Config struct {
	Env string

	Service string

	Version string

	Output io.Writer
}

func NewLogger(cfg Config) *slog.Logger {
	var handler slog.Handler

	out := cfg.Output
	if out == nil {
		out = os.Stdout
	}

	if cfg.Env == EnvLocal {
		opts := slogpretty.PrettyHandlerOptions{
			SlogOpts: &slog.HandlerOptions{Level: slog.LevelDebug},
		}
		handler = opts.NewPrettyHandler(out)
	} else {
		handler = slog.NewJSONHandler(out, &slog.HandlerOptions{
			Level: slog.LevelInfo,
		})
	}

	log := slog.New(&contextHandler{Handler: handler})

	attrs := make([]any, 0, 3)
	if cfg.Service != "" {
		attrs = append(attrs, slog.String("service", cfg.Service))
	}
	if cfg.Env != "" {
		attrs = append(attrs, slog.String("env", cfg.Env))
	}
	if cfg.Version != "" {
		attrs = append(attrs, slog.String("version", cfg.Version))
	}
	if len(attrs) > 0 {
		log = log.With(attrs...)
	}

	return log
}

func Err(err error) slog.Attr {
	if err == nil {
		return slog.String("error", "")
	}

	return slog.String("error", err.Error())
}

func Identifier(v string) slog.Attr {
	return slog.String("identifier", Mask(v))
}

func Masked(key, v string) slog.Attr {
	return slog.String(key, Mask(v))
}

func Mask(v string) string {
	if v == "" {
		return v
	}

	if strings.Contains(v, "@") {
		return maskEmail(v)
	}

	return maskPhone(v)
}

func maskEmail(v string) string {
	index := strings.LastIndex(v, "@")
	local := v[:index]
	if len(local) <= 1 {
		return strings.Repeat("*", len(local)) + v[index:]
	}

	mask := strings.Repeat("*", index-1)

	return v[:1] + mask + v[index:]
}

func maskPhone(v string) string {
	if len(v) <= 4 {
		return strings.Repeat("*", len(v))
	}

	return v[:2] + strings.Repeat("*", len(v)-4) + v[len(v)-2:]
}
