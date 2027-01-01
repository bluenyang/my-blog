package content

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/bluenyang/my-blog/apps/server/internal/store"
	"github.com/bluenyang/my-blog/apps/server/internal/store/db"
)

// Revision이 같으면 스냅샷의 내용도 같다.
type Revision struct {
	Epoch    string
	Version  int64
	MediaURL string
}

type Reader struct {
	Store    *store.Store
	MediaURL string
}

// Snapshot은 버전 확인과 본문 조회 사이에 발행이 일어나도 같은 시점의 값을 준다.
// skip이 참이면 나머지 조회를 생략하고 nil을 돌려준다.
func (r Reader) Snapshot(ctx context.Context, slug string, skip func(Revision) bool) (*SiteSnapshot, error) {
	// PostgreSQL은 이런 글자를 받지 않아 조회하면 오류가 난다
	if !utf8.ValidString(slug) || strings.ContainsRune(slug, 0) {
		return nil, ErrBlogNotFound
	}
	var rows snapshotRows
	var skipped bool
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := r.Store.InTx(ctx, opts, func(tx pgx.Tx) error {
		q := db.New(tx)
		v, err := q.SnapshotVersion(ctx, slug)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrBlogNotFound
		}
		if err != nil {
			return fmt.Errorf("read snapshot version: %w", err)
		}
		skipped = skip(Revision{Epoch: v.ContentEpoch, Version: v.ContentVersion, MediaURL: r.MediaURL})
		if skipped {
			return nil
		}
		return rows.load(ctx, q, v.ID)
	})
	if err != nil || skipped {
		return nil, err
	}
	// 목차와 이미지 해석, 글 수 계산 동안 연결을 붙잡지 않는다.
	return rows.assemble(r.MediaURL)
}

func (r *snapshotRows) load(ctx context.Context, q *db.Queries, blogID int64) error {
	var err error
	if r.blog, err = q.SnapshotBlog(ctx, blogID); err != nil {
		return fmt.Errorf("read blog: %w", err)
	}
	if r.categories, err = q.SnapshotCategories(ctx, blogID); err != nil {
		return fmt.Errorf("read categories: %w", err)
	}
	if r.tags, err = q.SnapshotTags(ctx, blogID); err != nil {
		return fmt.Errorf("read tags: %w", err)
	}
	if r.series, err = q.SnapshotSeries(ctx, blogID); err != nil {
		return fmt.Errorf("read series: %w", err)
	}
	if r.navigation, err = q.SnapshotNavigation(ctx, blogID); err != nil {
		return fmt.Errorf("read navigation: %w", err)
	}
	if r.covers, err = q.SnapshotCovers(ctx, blogID); err != nil {
		return fmt.Errorf("read covers: %w", err)
	}
	if r.gone, err = q.SnapshotGoneNumbers(ctx, blogID); err != nil {
		return fmt.Errorf("read gone numbers: %w", err)
	}
	posts, err := q.SnapshotPosts(ctx, blogID)
	if err != nil {
		return fmt.Errorf("read posts: %w", err)
	}
	r.posts = make([]db.Post, len(posts))
	r.authors = map[int64]db.User{}
	for i, p := range posts {
		r.posts[i] = p.Post
		r.authors[p.Post.AuthorID] = db.User{Nickname: p.Nickname, AvatarKey: p.AvatarKey}
	}
	tags, err := q.SnapshotPostTags(ctx, blogID)
	if err != nil {
		return fmt.Errorf("read post tags: %w", err)
	}
	r.postTags = make(map[int64][]int64, len(posts))
	for _, t := range tags {
		r.postTags[t.PostID] = append(r.postTags[t.PostID], t.TagID)
	}
	return nil
}
