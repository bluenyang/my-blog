// blogd는 여러 블로그가 함께 쓰는 콘텐츠 API 서버다.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/bluenyang/my-blog/apps/server/internal/api"
	"github.com/bluenyang/my-blog/apps/server/internal/config"
	"github.com/bluenyang/my-blog/apps/server/internal/content"
	"github.com/bluenyang/my-blog/apps/server/internal/store"
)

// version은 빌드할 때 -ldflags로 넣는다.
var version = "dev"

const usage = `usage: blogd <command>

commands:
  serve            HTTP 서버를 띄운다. DB 스키마는 바꾸지 않는다
  migrate up       아직 적용하지 않은 마이그레이션을 모두 적용한다
  migrate down     마지막 마이그레이션 하나를 되돌린다. 그 테이블의 데이터도 지워진다
  migrate status   마이그레이션마다 적용된 때를 출력한다
  import directus --blog <slug> [--json]
                   Directus의 블로그를 가져온다. 다시 돌리면 달라진 것만 고친다
  healthcheck      떠 있는 서버가 응답하는지 확인한다 (컨테이너용)
  version          버전을 출력한다
`

// errUsage는 명령을 잘못 썼다는 뜻이다. 종료 코드 2로 끝난다.
var errUsage = errors.New("invalid usage")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr)
	stop()

	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
	case errors.Is(err, errUsage):
		os.Exit(2)
	default:
		fmt.Fprintln(os.Stderr, "blogd:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("blogd", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { _, _ = io.WriteString(stderr, usage) }
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return errUsage
	}

	if args := flags.Args(); len(args) >= 2 && args[0] == "import" && args[1] == "directus" {
		return importDirectus(ctx, args[2:], getenv, stdout, stderr)
	}
	switch strings.Join(flags.Args(), " ") {
	case "version":
		_, err := fmt.Fprintln(stdout, version)
		return err
	case "serve":
		return serve(ctx, getenv, stderr)
	case "migrate up":
		return migrate(ctx, getenv, stdout, migrateUp)
	case "migrate down":
		return migrate(ctx, getenv, stdout, migrateDown)
	case "migrate status":
		return migrate(ctx, getenv, stdout, migrateStatus)
	case "healthcheck":
		return healthcheck(ctx, getenv)
	default:
		flags.Usage()
		return errUsage
	}
}

func serve(ctx context.Context, getenv func(string) string, stderr io.Writer) error {
	cfg, err := config.LoadServe(getenv)
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))

	st, err := store.Open(ctx, cfg.DatabaseURL.Reveal())
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer st.Close()

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	reader := content.Reader{Store: st, MediaURL: cfg.PublicMediaURL}
	return api.Serve(ctx, ln, api.NewHandler(logger, st.Ready, reader), logger)
}

func healthcheck(ctx context.Context, getenv func(string) string) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("parse address: %w", err)
	}
	// 모든 주소에서 듣고 있으면 자기 자신에게 묻는다
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "127.0.0.1"
	}

	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+"/healthz", http.NoBody)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	// 자기 자신에게 묻는 것이므로 HTTP_PROXY를 따르지 않는다
	client := &http.Client{
		Transport: &http.Transport{DisableKeepAlives: true},
		// 다른 곳의 200을 정상으로 치지 않는다
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("check health: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("check health: status %d", res.StatusCode)
	}
	return nil
}
