//go:build integration

package store

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bluenyang/my-blog/apps/server/internal/dbtest"
)

// fixture는 블로그 둘의 올바른 데이터다. 1x는 블로그 1, 2x는 블로그 2의 것이다.
// slug, 번호, 해시는 일부러 같게 두어 블로그끼리는 겹쳐도 되는 것을 함께 확인한다.
const fixture = `
INSERT INTO users (id, nickname, avatar_key) OVERRIDING SYSTEM VALUE VALUES (1, 'u', 'avatars/1.webp');
INSERT INTO blogs (id, slug, title, description, public_url, ccl_enabled, commercial_use, change_policy) OVERRIDING SYSTEM VALUE VALUES
  (1, 'a', 'A', '', 'https://a.example.com', false, false, 'noDerivative'),
  (2, 'b', 'B', '', 'https://b.example.com', true, true, 'allow');
INSERT INTO media (id, blog_id, key, content_hash, mime, width, height, alt, variants) OVERRIDING SYSTEM VALUE VALUES
  (11, 1, 'k1', 'h1', 'image/png', 1, 1, '', '[]'),
  (12, 1, 'k2', 'h2', 'image/png', 1, 1, '', '[]'),
  (21, 2, 'k1', 'h1', 'image/png', 1, 1, '', '[]');
INSERT INTO categories (id, blog_id, parent_id, slug, name, sort) OVERRIDING SYSTEM VALUE VALUES
  (11, 1, NULL, 's1', 'n', 0), (12, 1, 11, 's2', 'n', 0), (21, 2, NULL, 's1', 'n', 0);
INSERT INTO tags (id, blog_id, slug, name) OVERRIDING SYSTEM VALUE VALUES
  (11, 1, 's1', 'n'), (12, 1, 's2', 'n'), (21, 2, 's1', 'n');
INSERT INTO series (id, blog_id, slug, name, description, cover_media_id) OVERRIDING SYSTEM VALUE VALUES
  (11, 1, 's1', 'n', '', 11), (12, 1, 's2', 'n', '', NULL), (21, 2, 's1', 'n', '', 21);
INSERT INTO posts (id, blog_id, number, slug, title, status, visibility, author_id, category_id, series_id, series_position,
                   cover_media_id, content_md, content_html, toc, reading_minutes, content_hash, published_at, updated_at) OVERRIDING SYSTEM VALUE VALUES
  (11, 1, 1, 's', 't', 'published', 'public', 1, 11, 11, 1, 11, '', '', '[]', 1, 'h', now(), now()),
  (12, 1, 2, 's', 't', 'deleted', 'protected', 1, 11, 11, 2, NULL, '', '', '[]', 1, 'h', now(), now()),
  (13, 1, 3, 's', 't', 'draft', 'public', 1, 12, NULL, NULL, NULL, '', '', '[]', 1, 'h', NULL, now()),
  (21, 2, 1, 's', 't', 'published', 'public', 1, 21, 21, 1, 21, '', '', '[]', 1, 'h', now(), now());
INSERT INTO post_tags (blog_id, post_id, tag_id) VALUES (1, 11, 11), (2, 21, 21);
INSERT INTO navigations (id, blog_id, parent_id, label, url, sort) OVERRIDING SYSTEM VALUE VALUES
  (11, 1, NULL, 'l', NULL, 0), (12, 1, 11, 'l', '/x', 0), (21, 2, NULL, 'l', '/x', 0);
INSERT INTO post_tombstones (blog_id, number, purged_at) VALUES (1, 99, now()), (2, 99, now());
INSERT INTO legacy_ids (blog_id, entity, directus_id, user_id, category_id, tag_id, series_id, post_id, navigation_id, media_id) VALUES
  (1, 'user', 'd', 1, NULL, NULL, NULL, NULL, NULL, NULL),
  (2, 'user', 'd', 1, NULL, NULL, NULL, NULL, NULL, NULL),
  (1, 'category', 'd', NULL, 11, NULL, NULL, NULL, NULL, NULL),
  (2, 'category', 'd', NULL, 21, NULL, NULL, NULL, NULL, NULL),
  (1, 'tag', 'd', NULL, NULL, 11, NULL, NULL, NULL, NULL),
  (2, 'tag', 'd', NULL, NULL, 21, NULL, NULL, NULL, NULL),
  (1, 'series', 'd', NULL, NULL, NULL, 11, NULL, NULL, NULL),
  (2, 'series', 'd', NULL, NULL, NULL, 21, NULL, NULL, NULL),
  (1, 'post', 'd', NULL, NULL, NULL, NULL, 11, NULL, NULL),
  (2, 'post', 'd', NULL, NULL, NULL, NULL, 21, NULL, NULL),
  (1, 'navigation', 'd', NULL, NULL, NULL, NULL, NULL, 11, NULL),
  (2, 'navigation', 'd', NULL, NULL, NULL, NULL, NULL, 21, NULL),
  (1, 'media', 'd', NULL, NULL, NULL, NULL, NULL, NULL, 11),
  (2, 'media', 'd', NULL, NULL, NULL, NULL, NULL, NULL, 21),
  (1, 'user', 'e', 1, NULL, NULL, NULL, NULL, NULL, NULL),
  (1, 'media', 'e', NULL, NULL, NULL, NULL, NULL, NULL, 11);
`

func seeded(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := dbtest.New(t)
	if _, err := migrator(t, url).Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	pool := openPool(t, url)
	if _, err := pool.Exec(t.Context(), fixture); err != nil {
		t.Fatalf("insert fixture: %v", err)
	}
	return pool
}

// inRollback은 fn이 바꾼 것을 모두 되돌려 다음 시험에 남지 않게 한다.
func inRollback(t *testing.T, pool *pgxpool.Pool, fn func(pgx.Tx)) {
	t.Helper()
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(t.Context())) }()
	fn(tx)
}

const (
	checkViolation    = "23514"
	uniqueViolation   = "23505"
	foreignViolation  = "23503"
	restrictViolation = "23001"
)

// rejections는 올바른 행에서 하나만 바꿔, 그 제약 때문에만 거절되게 한다.
var rejections = []struct{ constraint, code, sql string }{
	// 다른 블로그의 것을 가리키는 참조
	{"posts_category_fkey", foreignViolation, "UPDATE posts SET category_id = 21 WHERE blog_id = 1 AND id = 11"},
	{"posts_series_fkey", foreignViolation, "UPDATE posts SET series_id = 21 WHERE blog_id = 1 AND id = 11"},
	{"posts_cover_fkey", foreignViolation, "UPDATE posts SET cover_media_id = 21 WHERE blog_id = 1 AND id = 11"},
	{"series_cover_fkey", foreignViolation, "UPDATE series SET cover_media_id = 21 WHERE blog_id = 1 AND id = 11"},
	{"categories_parent_fkey", foreignViolation, "UPDATE categories SET parent_id = 21 WHERE blog_id = 1 AND id = 12"},
	{"navigations_parent_fkey", foreignViolation, "UPDATE navigations SET parent_id = 21 WHERE blog_id = 1 AND id = 12"},
	{"post_tags_tag_fkey", foreignViolation, "INSERT INTO post_tags (blog_id, post_id, tag_id) VALUES (1, 11, 21)"},
	{"post_tags_post_fkey", foreignViolation, "INSERT INTO post_tags (blog_id, post_id, tag_id) VALUES (1, 21, 11)"},
	{"posts_author_id_fkey", foreignViolation, "UPDATE posts SET author_id = 9 WHERE blog_id = 1 AND id = 11"},

	{"users_nickname_check", checkViolation, "UPDATE users SET nickname = ''"},
	{"users_avatar_key_check", checkViolation, "UPDATE users SET avatar_key = ''"},

	{"blogs_slug_key", uniqueViolation, "UPDATE blogs SET slug = 'b' WHERE id = 1"},
	{"blogs_slug_check", checkViolation, "UPDATE blogs SET slug = '' WHERE id = 1"},
	{"blogs_title_check", checkViolation, "UPDATE blogs SET title = '' WHERE id = 1"},
	{"blogs_public_url_check", checkViolation, "UPDATE blogs SET public_url = 'a.example.com' WHERE id = 1"},
	{"blogs_change_policy_check", checkViolation, "UPDATE blogs SET change_policy = 'no' WHERE id = 1"},
	{"blogs_content_version_check", checkViolation, "UPDATE blogs SET content_version = -1 WHERE id = 1"},
	{"blogs_next_post_number_check", checkViolation, "UPDATE blogs SET next_post_number = 0 WHERE id = 1"},

	{"media_blog_id_key_key", uniqueViolation, "UPDATE media SET key = 'k2' WHERE blog_id = 1 AND id = 11"},
	{"media_blog_id_content_hash_key", uniqueViolation, "UPDATE media SET content_hash = 'h2' WHERE blog_id = 1 AND id = 11"},
	{"media_key_check", checkViolation, "UPDATE media SET key = '' WHERE blog_id = 1 AND id = 11"},
	{"media_content_hash_check", checkViolation, "UPDATE media SET content_hash = '' WHERE blog_id = 1 AND id = 11"},
	{"media_mime_check", checkViolation, "UPDATE media SET mime = '' WHERE blog_id = 1 AND id = 11"},
	{"media_width_check", checkViolation, "UPDATE media SET width = 0 WHERE blog_id = 1 AND id = 11"},
	{"media_height_check", checkViolation, "UPDATE media SET height = 0 WHERE blog_id = 1 AND id = 11"},
	{"media_variants_check", checkViolation, "UPDATE media SET variants = '{}' WHERE blog_id = 1 AND id = 11"},

	{"categories_blog_id_slug_key", uniqueViolation, "UPDATE categories SET slug = 's2' WHERE blog_id = 1 AND id = 11"},
	{"categories_slug_check", checkViolation, "UPDATE categories SET slug = '' WHERE blog_id = 1 AND id = 11"},
	{"categories_name_check", checkViolation, "UPDATE categories SET name = '' WHERE blog_id = 1 AND id = 11"},
	{"categories_parent_check", checkViolation, "UPDATE categories SET parent_id = id WHERE blog_id = 1 AND id = 11"},

	{"tags_blog_id_slug_key", uniqueViolation, "UPDATE tags SET slug = 's2' WHERE blog_id = 1 AND id = 11"},
	{"tags_slug_check", checkViolation, "UPDATE tags SET slug = '' WHERE blog_id = 1 AND id = 11"},
	{"tags_name_check", checkViolation, "UPDATE tags SET name = '' WHERE blog_id = 1 AND id = 11"},

	{"series_blog_id_slug_key", uniqueViolation, "UPDATE series SET slug = 's2' WHERE blog_id = 1 AND id = 11"},
	{"series_slug_check", checkViolation, "UPDATE series SET slug = '' WHERE blog_id = 1 AND id = 11"},
	{"series_name_check", checkViolation, "UPDATE series SET name = '' WHERE blog_id = 1 AND id = 11"},

	{"posts_blog_id_number_key", uniqueViolation, "UPDATE posts SET number = 2 WHERE blog_id = 1 AND id = 11"},
	{"posts_number_check", checkViolation, "UPDATE posts SET number = 0 WHERE blog_id = 1 AND id = 11"},
	{"posts_slug_check", checkViolation, "UPDATE posts SET slug = '' WHERE blog_id = 1 AND id = 11"},
	{"posts_title_check", checkViolation, "UPDATE posts SET title = '' WHERE blog_id = 1 AND id = 11"},
	{"posts_status_check", checkViolation, "UPDATE posts SET status = 'scheduled' WHERE blog_id = 1 AND id = 11"},
	{"posts_visibility_check", checkViolation, "UPDATE posts SET visibility = 'private' WHERE blog_id = 1 AND id = 11"},
	{"posts_toc_check", checkViolation, "UPDATE posts SET toc = '{}' WHERE blog_id = 1 AND id = 11"},
	{"posts_reading_minutes_check", checkViolation, "UPDATE posts SET reading_minutes = 0 WHERE blog_id = 1 AND id = 11"},
	{"posts_content_hash_check", checkViolation, "UPDATE posts SET content_hash = '' WHERE blog_id = 1 AND id = 11"},
	{"posts_published_check", checkViolation, "UPDATE posts SET published_at = NULL WHERE blog_id = 1 AND id = 11"},
	{"posts_series_check", checkViolation, "UPDATE posts SET series_position = NULL WHERE blog_id = 1 AND id = 11"},
	{"posts_series_check", checkViolation, "UPDATE posts SET series_id = NULL WHERE blog_id = 1 AND id = 11"},
	{"posts_series_position_check", checkViolation, "UPDATE posts SET series_position = 0 WHERE blog_id = 1 AND id = 11"},
	{"posts_series_position_key", uniqueViolation, "UPDATE posts SET series_position = 2 WHERE blog_id = 1 AND id = 11"},

	{"post_tags_pkey", uniqueViolation, "INSERT INTO post_tags (blog_id, post_id, tag_id) VALUES (1, 11, 11)"},

	{"navigations_label_check", checkViolation, "UPDATE navigations SET label = '' WHERE blog_id = 1 AND id = 11"},
	{"navigations_url_check", checkViolation, "UPDATE navigations SET url = '' WHERE blog_id = 1 AND id = 11"},
	{"navigations_parent_check", checkViolation, "UPDATE navigations SET parent_id = id WHERE blog_id = 1 AND id = 11"},

	{"post_tombstones_pkey", uniqueViolation, "INSERT INTO post_tombstones (blog_id, number, purged_at) VALUES (1, 99, now())"},
	{"post_tombstones_number_check", checkViolation, "UPDATE post_tombstones SET number = 0 WHERE blog_id = 1"},

	{"legacy_ids_pkey", uniqueViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, post_id) VALUES (1, 'post', 'd', 12)"},
	{"legacy_ids_entity_check", checkViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id) VALUES (1, 'page', 'x')"},
	{"legacy_ids_directus_id_check", checkViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, post_id) VALUES (1, 'post', '', 12)"},

	// 다른 블로그의 것이나 없는 것을 가리키는 매핑
	{"legacy_ids_user_id_fkey", foreignViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, user_id) VALUES (1, 'user', 'x', 9)"},
	{"legacy_ids_category_fkey", foreignViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, category_id) VALUES (1, 'category', 'x', 21)"},
	{"legacy_ids_tag_fkey", foreignViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, tag_id) VALUES (1, 'tag', 'x', 21)"},
	{"legacy_ids_series_fkey", foreignViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, series_id) VALUES (1, 'series', 'x', 21)"},
	{"legacy_ids_post_fkey", foreignViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, post_id) VALUES (1, 'post', 'x', 21)"},
	{"legacy_ids_navigation_fkey", foreignViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, navigation_id) VALUES (1, 'navigation', 'x', 21)"},
	{"legacy_ids_media_fkey", foreignViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, media_id) VALUES (1, 'media', 'x', 21)"},
	// 이미 다른 Directus 글이 가리키는 것
	{"legacy_ids_blog_id_category_id_key", uniqueViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, category_id) VALUES (1, 'category', 'x', 11)"},
	{"legacy_ids_blog_id_tag_id_key", uniqueViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, tag_id) VALUES (1, 'tag', 'x', 11)"},
	{"legacy_ids_blog_id_series_id_key", uniqueViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, series_id) VALUES (1, 'series', 'x', 11)"},
	{"legacy_ids_blog_id_post_id_key", uniqueViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, post_id) VALUES (1, 'post', 'x', 11)"},
	{"legacy_ids_blog_id_navigation_id_key", uniqueViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, navigation_id) VALUES (1, 'navigation', 'x', 11)"},
	// 맞는 열이 비었거나, 다른 종류의 열까지 채운 매핑
	{"legacy_ids_user_check", checkViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id) VALUES (1, 'user', 'x')"},
	{"legacy_ids_user_check", checkViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, tag_id, user_id) VALUES (1, 'tag', 'x', 12, 1)"},
	{"legacy_ids_category_check", checkViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id) VALUES (1, 'category', 'x')"},
	{"legacy_ids_category_check", checkViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, tag_id, category_id) VALUES (1, 'tag', 'x', 12, 12)"},
	{"legacy_ids_tag_check", checkViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id) VALUES (1, 'tag', 'x')"},
	{"legacy_ids_tag_check", checkViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, post_id, tag_id) VALUES (1, 'post', 'x', 12, 12)"},
	{"legacy_ids_series_check", checkViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id) VALUES (1, 'series', 'x')"},
	{"legacy_ids_series_check", checkViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, tag_id, series_id) VALUES (1, 'tag', 'x', 12, 12)"},
	{"legacy_ids_post_check", checkViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id) VALUES (1, 'post', 'x')"},
	{"legacy_ids_post_check", checkViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, tag_id, post_id) VALUES (1, 'tag', 'x', 12, 12)"},
	{"legacy_ids_navigation_check", checkViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id) VALUES (1, 'navigation', 'x')"},
	{"legacy_ids_navigation_check", checkViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, tag_id, navigation_id) VALUES (1, 'tag', 'x', 12, 12)"},
	{"legacy_ids_media_check", checkViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id) VALUES (1, 'media', 'x')"},
	{"legacy_ids_media_check", checkViolation, "INSERT INTO legacy_ids (blog_id, entity, directus_id, tag_id, media_id) VALUES (1, 'tag', 'x', 12, 12)"},
}

func TestSchemaRejects(t *testing.T) {
	t.Parallel()
	pool := seeded(t)
	for _, tt := range rejections {
		t.Run(tt.constraint, func(t *testing.T) {
			inRollback(t, pool, func(tx pgx.Tx) {
				_, err := tx.Exec(t.Context(), tt.sql)
				var pgErr *pgconn.PgError
				if !errors.As(err, &pgErr) || pgErr.Code != tt.code || pgErr.ConstraintName != tt.constraint {
					t.Errorf("%s\nerror = %v, want %s on %s", tt.sql, err, tt.code, tt.constraint)
				}
			})
		})
	}
}

// 제약을 더하면 거절되는 예시도 더하게 한다.
func TestEveryConstraintIsCovered(t *testing.T) {
	t.Parallel()
	pool := seeded(t)
	// 뺀 것: id 하나짜리 기본 키와 (blog_id, id)는 id가 저절로 정해져 겹칠 수 없고,
	// blogs를 가리키는 외래 키는 TestTenantColumns가 본다
	rows, err := pool.Query(t.Context(), `
		SELECT c.conname
		FROM pg_constraint c
		WHERE c.connamespace = 'public'::regnamespace
		  AND c.contype IN ('c', 'u', 'p', 'f')
		  AND c.conrelid <> 'goose_db_version'::regclass
		  AND c.confrelid <> 'blogs'::regclass
		  AND pg_get_constraintdef(c.oid) NOT IN ('PRIMARY KEY (id)', 'UNIQUE (blog_id, id)')`)
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatal("no constraints found")
	}
	for _, name := range names {
		covered := slices.ContainsFunc(rejections, func(r struct{ constraint, code, sql string }) bool { return r.constraint == name })
		if !covered {
			t.Errorf("constraint %s has no rejected example", name)
		}
	}
}

// 테이블을 더해도 블로그가 섞이지 않는 모양을 지키게 한다.
func TestTenantColumns(t *testing.T) {
	t.Parallel()
	pool := seeded(t)
	tests := []struct{ name, sql string }{
		{"blog_id가 없거나 비울 수 있는 테이블", `
			SELECT c.relname FROM pg_class c
			LEFT JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'blog_id'
			WHERE c.relnamespace = 'public'::regnamespace AND c.relkind = 'r'
			  AND c.relname NOT IN ('users', 'blogs', 'goose_db_version')
			  AND a.attnotnull IS NOT TRUE`},
		{"blogs를 가리키지 않는 테이블", `
			SELECT c.relname FROM pg_class c
			WHERE c.relnamespace = 'public'::regnamespace AND c.relkind = 'r'
			  AND c.relname NOT IN ('users', 'blogs', 'goose_db_version', 'post_tags')
			  AND NOT EXISTS (SELECT FROM pg_constraint f
			                  WHERE f.conrelid = c.oid AND f.contype = 'f' AND f.confrelid = 'blogs'::regclass
			                    AND pg_get_constraintdef(f.oid) LIKE 'FOREIGN KEY (blog_id) %')`},
		{"(blog_id, id)가 유일하지 않은 테이블", `
			SELECT c.relname FROM pg_class c
			JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'id'
			WHERE c.relnamespace = 'public'::regnamespace AND c.relkind = 'r'
			  AND c.relname NOT IN ('users', 'blogs', 'goose_db_version')
			  AND NOT EXISTS (SELECT FROM pg_constraint u
			                  WHERE u.conrelid = c.oid AND pg_get_constraintdef(u.oid) = 'UNIQUE (blog_id, id)')`},
		{"blog_id 없이 블로그의 것을 가리키는 외래 키", `
			SELECT f.conname FROM pg_constraint f
			WHERE f.connamespace = 'public'::regnamespace AND f.contype = 'f'
			  AND f.confrelid NOT IN ('users'::regclass, 'blogs'::regclass)
			  AND (pg_get_constraintdef(f.oid) NOT LIKE 'FOREIGN KEY (blog_id, %'
			       OR pg_get_constraintdef(f.oid) NOT LIKE '%(blog_id, id)%')`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, err := pool.Query(t.Context(), tt.sql)
			if err != nil {
				t.Fatal(err)
			}
			found, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				t.Fatal(err)
			}
			if len(found) != 0 {
				t.Errorf("found %v", found)
			}
		})
	}
}

func TestDeletes(t *testing.T) {
	t.Parallel()
	pool := seeded(t)
	rejected := []struct{ name, sql, constraint string }{
		{"글이 있는 카테고리", "DELETE FROM categories WHERE blog_id = 1 AND id = 12", "posts_category_fkey"},
		{"하위가 있는 카테고리", "DELETE FROM categories WHERE blog_id = 1 AND id = 11", "categories_parent_fkey"},
		{"글이 있는 시리즈", "DELETE FROM series WHERE blog_id = 1 AND id = 11", "posts_series_fkey"},
	}
	for _, tt := range rejected {
		t.Run(tt.name, func(t *testing.T) {
			inRollback(t, pool, func(tx pgx.Tx) {
				// 카테고리 11은 글과 하위가 모두 막으므로 글을 먼저 옮긴다
				if tt.constraint == "categories_parent_fkey" {
					if _, err := tx.Exec(t.Context(), "UPDATE posts SET category_id = 12 WHERE blog_id = 1"); err != nil {
						t.Fatal(err)
					}
				}
				_, err := tx.Exec(t.Context(), tt.sql)
				var pgErr *pgconn.PgError
				if !errors.As(err, &pgErr) || pgErr.Code != restrictViolation || pgErr.ConstraintName != tt.constraint {
					t.Errorf("error = %v, want %s on %s", err, restrictViolation, tt.constraint)
				}
			})
		})
	}

	allowed := []struct{ name, sql, check string }{
		{
			"표지 이미지를 지우면 표지만 비운다", "DELETE FROM media WHERE blog_id = 1 AND id = 11",
			`SELECT (SELECT blog_id = 1 AND cover_media_id IS NULL FROM posts WHERE blog_id = 1 AND id = 11)
			    AND (SELECT blog_id = 1 AND cover_media_id IS NULL FROM series WHERE blog_id = 1 AND id = 11)`,
		},
		{
			"태그를 지우면 글에서 떼어진다", "DELETE FROM tags WHERE blog_id = 1 AND id = 11",
			"SELECT (SELECT count(*) FROM post_tags WHERE blog_id = 1) = 0 AND (SELECT count(*) FROM posts WHERE blog_id = 1) = 3",
		},
		{
			"메뉴를 지우면 하위도 지운다", "DELETE FROM navigations WHERE blog_id = 1 AND id = 11",
			"SELECT (SELECT count(*) FROM navigations WHERE blog_id = 1) = 0",
		},
	}
	for _, tt := range allowed {
		t.Run(tt.name, func(t *testing.T) {
			inRollback(t, pool, func(tx pgx.Tx) {
				if _, err := tx.Exec(t.Context(), tt.sql); err != nil {
					t.Fatal(err)
				}
				var ok bool
				if err := tx.QueryRow(t.Context(), tt.check).Scan(&ok); err != nil || !ok {
					t.Errorf("check = %v, %v", ok, err)
				}
			})
		})
	}
}

// 가져온 것을 지우면 그 매핑만 함께 지워진다.
func TestDeletesRemoveLegacyIDs(t *testing.T) {
	t.Parallel()
	pool := seeded(t)
	inRollback(t, pool, func(tx pgx.Tx) {
		exec := func(sql string) {
			t.Helper()
			if _, err := tx.Exec(t.Context(), sql); err != nil {
				t.Fatalf("%s: %v", sql, err)
			}
		}
		left := func(blogID int) []string {
			t.Helper()
			rows, err := tx.Query(t.Context(), "SELECT DISTINCT entity FROM legacy_ids WHERE blog_id = $1 ORDER BY entity", blogID)
			if err != nil {
				t.Fatal(err)
			}
			entities, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				t.Fatal(err)
			}
			return entities
		}

		other := left(2)
		exec("DELETE FROM posts WHERE blog_id = 1")
		exec("DELETE FROM series WHERE blog_id = 1")
		exec("DELETE FROM categories WHERE blog_id = 1 AND parent_id IS NOT NULL")
		exec("DELETE FROM categories WHERE blog_id = 1")
		exec("DELETE FROM tags WHERE blog_id = 1")
		exec("DELETE FROM navigations WHERE blog_id = 1")
		exec("DELETE FROM media WHERE blog_id = 1")
		if got := left(1); !slices.Equal(got, []string{"user"}) {
			t.Errorf("blog 1 still maps %v, want only user", got)
		}
		if got := left(2); len(got) != 7 || !slices.Equal(got, other) {
			t.Errorf("blog 2 maps %v, want %v", got, other)
		}

		exec("DELETE FROM posts WHERE blog_id = 2")
		exec("DELETE FROM users WHERE id = 1")
		if got := left(1); len(got) != 0 {
			t.Errorf("blog 1 still maps %v", got)
		}
	})
}

func TestSeriesReorder(t *testing.T) {
	t.Parallel()
	pool := seeded(t)
	const deferred = "SET CONSTRAINTS posts_series_position_key DEFERRED"
	const first = "UPDATE posts SET series_position = 2 WHERE blog_id = 1 AND id = 11"
	const second = "UPDATE posts SET series_position = 1 WHERE blog_id = 1 AND id = 12"
	tests := []struct {
		name       string
		statements []string
		ok         bool
	}{
		{"미루지 않으면 겹치는 순간 거절한다", []string{first, second}, false},
		{"미뤄도 겹친 채로는 커밋할 수 없다", []string{deferred, first}, false},
		{"미루면 하나씩 바꿀 수 있다", []string{deferred, first, second}, true},
	}
	// 성공하는 것이 데이터를 바꾸므로 마지막에 둔다
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
				for _, sql := range tt.statements {
					if _, err := tx.Exec(t.Context(), sql); err != nil {
						return err
					}
				}
				return nil
			})
			if tt.ok {
				if err != nil {
					t.Errorf("error = %v", err)
				}
				return
			}
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.ConstraintName != "posts_series_position_key" {
				t.Errorf("error = %v, want posts_series_position_key", err)
			}
		})
	}
	var swapped bool
	if err := pool.QueryRow(t.Context(),
		"SELECT array_agg(id ORDER BY series_position) = '{12,11}' FROM posts WHERE blog_id = 1 AND series_id = 11").Scan(&swapped); err != nil || !swapped {
		t.Errorf("swapped = %v, %v", swapped, err)
	}
}
