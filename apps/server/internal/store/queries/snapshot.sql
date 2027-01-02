-- name: SnapshotVersion :one
-- 조건부 요청은 본문과 블로그 설명을 읽기 전에 끝낼 수 있다.
SELECT id, content_version, content_epoch::text AS content_epoch FROM blogs WHERE slug = $1;

-- name: SnapshotBlog :one
SELECT * FROM blogs WHERE id = sqlc.arg(blog_id);

-- name: SnapshotCategories :many
SELECT * FROM categories WHERE blog_id = $1 ORDER BY sort, id;

-- name: SnapshotTags :many
SELECT * FROM tags WHERE blog_id = $1 ORDER BY name, id;

-- name: SnapshotSeries :many
SELECT * FROM series WHERE blog_id = $1 ORDER BY name, id;

-- name: SnapshotNavigation :many
SELECT * FROM navigations WHERE blog_id = $1 ORDER BY sort, id;

-- name: SnapshotPosts :many
SELECT sqlc.embed(p), u.nickname, u.avatar_key
FROM posts AS p
JOIN users AS u ON u.id = p.author_id
WHERE p.blog_id = $1 AND p.status = 'published' AND p.visibility = 'public'
ORDER BY p.published_at DESC, p.number DESC;

-- name: SnapshotPostTags :many
SELECT pt.post_id, pt.tag_id
FROM post_tags AS pt
JOIN posts AS p ON p.blog_id = pt.blog_id AND p.id = pt.post_id
WHERE pt.blog_id = $1 AND p.status = 'published' AND p.visibility = 'public'
ORDER BY pt.post_id, pt.tag_id;

-- name: SnapshotCovers :many
SELECT m.* FROM media AS m
WHERE m.blog_id = sqlc.arg(blog_id) AND m.id IN (
    SELECT p.cover_media_id FROM posts AS p
    WHERE p.blog_id = sqlc.arg(blog_id) AND p.status = 'published' AND p.visibility = 'public'
    UNION ALL
    SELECT s.cover_media_id FROM series AS s WHERE s.blog_id = sqlc.arg(blog_id)
);

-- name: SnapshotGoneNumbers :many
-- 번호가 겹치면 남아 있는 행의 공개 상태가 우선이다.
SELECT p.number FROM posts AS p
WHERE p.blog_id = sqlc.arg(blog_id) AND p.status = 'deleted'
    AND p.published_at IS NOT NULL AND p.visibility = 'public'
UNION
SELECT t.number FROM post_tombstones AS t
WHERE t.blog_id = sqlc.arg(blog_id) AND NOT EXISTS (
    SELECT FROM posts AS p WHERE p.blog_id = t.blog_id AND p.number = t.number
)
ORDER BY number;
