package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/bluenyang/my-blog/apps/server/internal/config"
	"github.com/bluenyang/my-blog/apps/server/internal/directus"
	"github.com/bluenyang/my-blog/apps/server/internal/importer"
	"github.com/bluenyang/my-blog/apps/server/internal/media"
	"github.com/bluenyang/my-blog/apps/server/internal/store"
)

func importDirectus(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("blogd import directus", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { _, _ = io.WriteString(stderr, usage) }
	blog := flags.String("blog", "", "")
	asJSON := flags.Bool("json", false, "")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return errUsage
	}
	if *blog == "" || flags.NArg() > 0 {
		flags.Usage()
		return errUsage
	}

	cfg, err := config.Load(getenv, config.Import...)
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, cfg.DatabaseURL.Reveal())
	if err != nil {
		return fmt.Errorf("open store: %w", err)
	}
	defer st.Close()
	bucket, err := media.OpenS3(ctx, media.S3Config{
		Endpoint: cfg.S3Endpoint, Region: cfg.S3Region, Bucket: cfg.S3Bucket,
		AccessKey: cfg.S3AccessKey.Reveal(), SecretKey: cfg.S3SecretKey.Reveal(),
	})
	if err != nil {
		return err
	}

	im := &importer.Importer{
		Source:   directus.New(cfg.DirectusURL, cfg.DirectusToken.Reveal()),
		Bucket:   bucket,
		Store:    st,
		MediaURL: cfg.PublicMediaURL,
	}
	report, err := im.Run(ctx, *blog)
	if err != nil {
		return fmt.Errorf("import %s: %w", *blog, err)
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(report)
	}
	return report.WriteText(stdout)
}
