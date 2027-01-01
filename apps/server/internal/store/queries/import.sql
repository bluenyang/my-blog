-- blogd import directus가 쓴다. 지금 있는 것을 모두 읽어 비교하고, 달라진 것만 쓴다.

-- name: TryLockImports :one
-- 연결이 쥐는 잠금이라 트랜잭션이 끝나도 남는다.
SELECT pg_try_advisory_lock(hashtextextended('blogd import', 0));

-- name: UnlockImports :exec
SELECT pg_advisory_unlock(hashtextextended('blogd import', 0));

-- name: FindBlog :one
SELECT * FROM blogs WHERE slug = $1;

-- name: NextBlogID :one
-- 이미지 키에 블로그의 id가 들어가 블로그를 만들기 전에 알아야 한다. 번호를 쓰지 않고 보기만 하므로,
-- 가져오기가 실패해도 다음에 같은 id로 다시 시도해 올려 둔 이미지를 쓴다.
SELECT (coalesce(pg_sequence_last_value(pg_get_serial_sequence('blogs', 'id')::regclass), 0) + 1)::bigint AS id;

-- name: InsertBlog :exec
INSERT INTO blogs (id, slug, title, description, public_url, ccl_enabled, commercial_use, change_policy, license_note)
OVERRIDING SYSTEM VALUE
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: UseBlogID :exec
SELECT setval(pg_get_serial_sequence('blogs', 'id')::regclass, sqlc.arg(id)::bigint);

-- name: UpdateBlog :exec
UPDATE blogs
SET title = $2, description = $3, public_url = $4, ccl_enabled = $5, commercial_use = $6, change_policy = $7,
    license_note = $8, content_version = $9, next_post_number = $10
WHERE id = $1;

-- name: ListLegacyIDs :many
SELECT * FROM legacy_ids WHERE blog_id = $1;

-- name: PutLegacyID :exec
INSERT INTO legacy_ids (blog_id, entity, directus_id, user_id, category_id, tag_id, series_id, post_id, navigation_id, media_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (blog_id, entity, directus_id) DO UPDATE
SET media_id = excluded.media_id;

-- name: DeleteLegacyID :exec
DELETE FROM legacy_ids WHERE blog_id = $1 AND entity = $2 AND directus_id = $3;

-- name: ListImportedUsers :many
-- 사용자는 블로그에 속하지 않는다. shared는 다른 블로그도 이 사용자를 쓴다는 뜻이다.
SELECT sqlc.embed(u),
       (EXISTS (SELECT FROM legacy_ids AS o WHERE o.user_id = u.id AND o.blog_id <> sqlc.arg(blog_id))
           OR EXISTS (SELECT FROM posts AS p WHERE p.author_id = u.id AND p.blog_id <> sqlc.arg(blog_id)))::boolean AS shared
FROM users AS u
WHERE u.id IN (SELECT l.user_id FROM legacy_ids AS l WHERE l.blog_id = sqlc.arg(blog_id));

-- name: InsertUser :one
INSERT INTO users (nickname, avatar_key) VALUES ($1, $2) RETURNING id;

-- name: UpdateUser :exec
-- memberships는 v1.1.0에 생긴다. 그 전에는 이 블로그로 가져온 사용자인지로 거른다.
UPDATE users SET nickname = $2, avatar_key = $3
WHERE users.id = $1 AND users.id IN (SELECT l.user_id FROM legacy_ids AS l WHERE l.blog_id = sqlc.arg(blog_id));

-- name: ListMedia :many
SELECT * FROM media WHERE blog_id = $1;

-- name: InsertMedia :one
INSERT INTO media (blog_id, key, content_hash, mime, width, height, alt, variants)
VALUES ($1, $2, $3, $4, $5, $6, '', $7)
RETURNING id;

-- name: UpdateMedia :exec
UPDATE media SET key = $3, mime = $4, width = $5, height = $6, variants = $7 WHERE blog_id = $1 AND id = $2;

-- name: ListCategories :many
SELECT * FROM categories WHERE blog_id = $1;

-- name: ParkCategories :exec
-- 서로 바뀐 slug나 지울 것의 slug를 쓸 수 있게 잠시 비켜 둔다. 뒤이어 모두 고치거나 지운다.
UPDATE categories SET slug = '~' || id, parent_id = NULL WHERE blog_id = $1 AND id = ANY (sqlc.arg(ids)::bigint[]);

-- name: InsertCategory :one
INSERT INTO categories (blog_id, parent_id, slug, name, icon, sort) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id;

-- name: UpdateCategory :exec
UPDATE categories SET parent_id = $3, slug = $4, name = $5, icon = $6, sort = $7 WHERE blog_id = $1 AND id = $2;

-- name: DeleteCategories :exec
DELETE FROM categories WHERE blog_id = $1 AND id = ANY (sqlc.arg(ids)::bigint[]);

-- name: ListTags :many
SELECT * FROM tags WHERE blog_id = $1;

-- name: ParkTags :exec
UPDATE tags SET slug = '~' || id WHERE blog_id = $1 AND id = ANY (sqlc.arg(ids)::bigint[]);

-- name: InsertTag :one
INSERT INTO tags (blog_id, slug, name) VALUES ($1, $2, $3) RETURNING id;

-- name: UpdateTag :exec
UPDATE tags SET slug = $3, name = $4 WHERE blog_id = $1 AND id = $2;

-- name: DeleteTags :exec
DELETE FROM tags WHERE blog_id = $1 AND id = ANY (sqlc.arg(ids)::bigint[]);

-- name: ListSeries :many
SELECT * FROM series WHERE blog_id = $1;

-- name: ParkSeries :exec
UPDATE series SET slug = '~' || id WHERE blog_id = $1 AND id = ANY (sqlc.arg(ids)::bigint[]);

-- name: InsertSeries :one
INSERT INTO series (blog_id, slug, name, description, icon, cover_media_id) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id;

-- name: UpdateSeries :exec
UPDATE series SET slug = $3, name = $4, description = $5, cover_media_id = $6 WHERE blog_id = $1 AND id = $2;

-- name: DeleteSeries :exec
DELETE FROM series WHERE blog_id = $1 AND id = ANY (sqlc.arg(ids)::bigint[]);

-- name: ListNavigations :many
SELECT * FROM navigations WHERE blog_id = $1;

-- name: InsertNavigation :one
INSERT INTO navigations (blog_id, parent_id, label, url, icon, sort) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id;

-- name: UpdateNavigation :exec
UPDATE navigations SET parent_id = $3, label = $4, url = $5, icon = $6, sort = $7 WHERE blog_id = $1 AND id = $2;

-- name: DeleteNavigations :exec
DELETE FROM navigations WHERE blog_id = $1 AND id = ANY (sqlc.arg(ids)::bigint[]);

-- name: ListPosts :many
SELECT * FROM posts WHERE blog_id = $1 ORDER BY number;

-- name: ListPostTags :many
SELECT post_id, tag_id FROM post_tags WHERE blog_id = $1;

-- name: ListTombstones :many
SELECT number FROM post_tombstones WHERE blog_id = $1;

-- name: ParkPosts :exec
-- 번호를 서로 바꿀 때 잠시 비켜 둔다.
UPDATE posts SET number = number + 1000000000000 WHERE blog_id = $1 AND id = ANY (sqlc.arg(ids)::bigint[]);

-- name: InsertPost :one
INSERT INTO posts (blog_id, number, slug, title, summary, status, visibility, author_id, category_id, series_id, series_position,
                   cover_media_id, content_md, content_html, toc, reading_minutes, content_hash, published_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19)
RETURNING id;

-- name: UpdatePost :exec
UPDATE posts
SET number = $3, slug = $4, title = $5, summary = $6, status = $7, visibility = $8, author_id = $9, category_id = $10,
    series_id = $11, series_position = $12, cover_media_id = $13, content_md = $14, content_html = $15, toc = $16,
    reading_minutes = $17, content_hash = $18, published_at = $19, updated_at = $20
WHERE blog_id = $1 AND id = $2;

-- name: ClearPostTags :exec
DELETE FROM post_tags WHERE blog_id = $1 AND post_id = $2;

-- name: AddPostTags :exec
INSERT INTO post_tags (blog_id, post_id, tag_id)
SELECT sqlc.arg(blog_id)::bigint, sqlc.arg(post_id)::bigint, unnest(sqlc.arg(tag_ids)::bigint[]);
