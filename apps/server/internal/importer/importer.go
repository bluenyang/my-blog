// Package importer는 Directus의 블로그 하나를 DB와 저장소로 옮긴다. 다시 돌리면 달라진 것만 고친다.
package importer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/bluenyang/my-blog/apps/server/internal/directus"
	"github.com/bluenyang/my-blog/apps/server/internal/media"
	"github.com/bluenyang/my-blog/apps/server/internal/render"
	"github.com/bluenyang/my-blog/apps/server/internal/store"
	"github.com/bluenyang/my-blog/apps/server/internal/store/db"
)

// Importer는 가져오기에 필요한 것을 묶는다.
type Importer struct {
	Source *directus.Client
	Bucket media.Bucket
	Store  *store.Store
	// MediaURL은 본문의 이미지 주소 앞에 붙는다.
	MediaURL string
}

// ProblemsError는 원본이나 이미지에 문제가 있어 아무것도 쓰지 않았다는 뜻이다. 한 번에 고칠 수 있게 모두 담는다.
type ProblemsError struct{ Problems []string }

func (e *ProblemsError) Error() string {
	return fmt.Sprintf("nothing was imported, %d problem(s):\n  - %s", len(e.Problems), strings.Join(e.Problems, "\n  - "))
}

func problemsError(problems []string) error {
	if len(problems) == 0 {
		return nil
	}
	return &ProblemsError{Problems: problems}
}

// Run은 slug의 블로그를 가져온다. 이미지를 모두 올리고 렌더링한 뒤에 DB를 트랜잭션 하나로 쓴다.
func (im *Importer) Run(ctx context.Context, slug string) (Report, error) {
	// 이미지를 다 받은 뒤에야 DB가 준비되지 않은 것을 알면 오래 기다린 것이 헛일이 된다
	if err := im.Store.Ready(ctx); err != nil {
		return Report{}, fmt.Errorf("check database: %w", err)
	}
	// 원본을 읽은 뒤에 차례를 기다리면, 그 사이에 숨긴 글을 옛 원본으로 다시 공개할 수 있다
	session, err := im.Store.BeginImport(ctx)
	if err != nil {
		return Report{}, err
	}
	defer session.Close(ctx)
	source, err := im.Source.Content(ctx, slug)
	if err != nil {
		return Report{}, err
	}
	content, problems := validate(source)
	if err := problemsError(problems); err != nil {
		return Report{}, err
	}

	library := &media.Library{Bucket: im.Bucket}
	if library.BlogID, library.Known, err = knownImages(ctx, session, slug); err != nil {
		return Report{}, err
	}
	p := &preparer{source: im.Source, library: library, mediaURL: im.MediaURL, renderer: render.New(), content: content}
	if err := p.run(ctx); err != nil {
		return Report{}, err
	}

	var report Report
	err = session.InTx(ctx, pgx.TxOptions{}, func(tx pgx.Tx) error {
		w := &writer{ctx: ctx, tx: tx, q: db.New(tx), blogID: library.BlogID, content: content}
		if err := w.run(); err != nil {
			return err
		}
		report = w.report
		return nil
	})
	if err != nil {
		return Report{}, err
	}
	report.describe(content)
	report.Uploaded = p.uploaded
	return report, nil
}

// knownImages는 이미지 키에 쓸 블로그 id와 이미 저장한 이미지를 읽는다.
func knownImages(ctx context.Context, session *store.ImportSession, slug string) (blogID int64, known map[string]media.Image, err error) {
	err = session.InTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		q := db.New(tx)
		blog, _, err := findBlog(ctx, q, slug)
		if err != nil {
			return err
		}
		blogID = blog.ID
		rows, err := q.ListMedia(ctx, blogID)
		if err != nil {
			return fmt.Errorf("list media: %w", err)
		}
		known = make(map[string]media.Image, len(rows))
		for _, row := range rows {
			if known[row.ContentHash], err = imageOf(row); err != nil {
				return err
			}
		}
		return nil
	})
	return blogID, known, err
}

// findBlog는 블로그가 아직 없으면 만들 때 쓸 id만 담아 준다.
func findBlog(ctx context.Context, q *db.Queries, slug string) (blog db.Blog, exists bool, err error) {
	blog, err = q.FindBlog(ctx, slug)
	if err == nil {
		return blog, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return db.Blog{}, false, fmt.Errorf("find blog: %w", err)
	}
	id, err := q.NextBlogID(ctx)
	if err != nil {
		return db.Blog{}, false, fmt.Errorf("read next blog id: %w", err)
	}
	return db.Blog{ID: id, NextPostNumber: 1}, false, nil
}

func imageOf(row db.Medium) (media.Image, error) {
	image := media.Image{Key: row.Key, Hash: row.ContentHash, MIME: row.Mime, Width: int(row.Width), Height: int(row.Height)}
	if err := json.Unmarshal(row.Variants, &image.Variants); err != nil {
		return media.Image{}, fmt.Errorf("decode variants of %s: %w", row.Key, err)
	}
	return image, nil
}
