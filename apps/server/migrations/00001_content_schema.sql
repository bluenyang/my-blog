-- 블로그에 속한 것끼리의 참조는 (blog_id, id) 복합 외래 키로 건다. 다른 블로그의 것을 가리키면 DB가 거절한다.

-- +goose Up
CREATE TABLE users (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    nickname   text NOT NULL CHECK (nickname <> ''),
    -- 사용자는 블로그에 속하지 않으므로 media를 참조하지 않고 저장소의 키를 둔다
    avatar_key text CHECK (avatar_key <> '')
);

CREATE TABLE blogs (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    slug             text NOT NULL UNIQUE CHECK (slug <> ''),
    title            text NOT NULL CHECK (title <> ''),
    description      text NOT NULL,
    public_url       text NOT NULL CHECK (public_url ~ '^https?://'),
    ccl_enabled      boolean NOT NULL,
    commercial_use   boolean NOT NULL,
    change_policy    text NOT NULL CHECK (change_policy IN ('allow', 'shareAlike', 'noDerivative')),
    license_note     text,
    content_version  bigint NOT NULL DEFAULT 0 CHECK (content_version >= 0),
    -- 지운 글의 번호를 다시 쓰지 않도록 posts의 최댓값으로 구하지 않고 따로 센다
    next_post_number bigint NOT NULL DEFAULT 1 CHECK (next_post_number > 0)
);

CREATE TABLE media (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    blog_id      bigint NOT NULL REFERENCES blogs (id),
    key          text NOT NULL CHECK (key <> ''),
    content_hash text NOT NULL CHECK (content_hash <> ''),
    mime         text NOT NULL CHECK (mime <> ''),
    width        integer NOT NULL CHECK (width > 0),
    height       integer NOT NULL CHECK (height > 0),
    alt          text NOT NULL,
    variants     jsonb NOT NULL CHECK (jsonb_typeof(variants) = 'array'),
    UNIQUE (blog_id, id),
    UNIQUE (blog_id, key),
    UNIQUE (blog_id, content_hash)
);

CREATE TABLE categories (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    blog_id   bigint NOT NULL REFERENCES blogs (id),
    parent_id bigint,
    slug      text NOT NULL CHECK (slug <> ''),
    name      text NOT NULL CHECK (name <> ''),
    icon      text,
    sort      integer NOT NULL,
    UNIQUE (blog_id, id),
    UNIQUE (blog_id, slug),
    CONSTRAINT categories_parent_fkey
        FOREIGN KEY (blog_id, parent_id) REFERENCES categories (blog_id, id) ON DELETE RESTRICT,
    CONSTRAINT categories_parent_check CHECK (parent_id <> id)
);

CREATE TABLE tags (
    id      bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    blog_id bigint NOT NULL REFERENCES blogs (id),
    slug    text NOT NULL CHECK (slug <> ''),
    name    text NOT NULL CHECK (name <> ''),
    UNIQUE (blog_id, id),
    UNIQUE (blog_id, slug)
);

CREATE TABLE series (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    blog_id        bigint NOT NULL REFERENCES blogs (id),
    slug           text NOT NULL CHECK (slug <> ''),
    name           text NOT NULL CHECK (name <> ''),
    description    text NOT NULL,
    icon           text,
    cover_media_id bigint,
    UNIQUE (blog_id, id),
    UNIQUE (blog_id, slug),
    -- 열을 적지 않으면 blog_id까지 NULL로 만들려다 실패한다
    CONSTRAINT series_cover_fkey
        FOREIGN KEY (blog_id, cover_media_id) REFERENCES media (blog_id, id) ON DELETE SET NULL (cover_media_id)
);

CREATE TABLE posts (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    blog_id         bigint NOT NULL REFERENCES blogs (id),
    number          bigint NOT NULL CHECK (number > 0),
    -- 글은 번호로 찾고 slug는 지금 URL인지 볼 때만 쓰므로 겹쳐도 된다
    slug            text NOT NULL CHECK (slug <> ''),
    title           text NOT NULL CHECK (title <> ''),
    summary         text,
    status          text NOT NULL CHECK (status IN ('draft', 'published', 'deleted')),
    visibility      text NOT NULL CHECK (visibility IN ('public', 'protected')),
    author_id       bigint NOT NULL REFERENCES users (id),
    category_id     bigint NOT NULL,
    series_id       bigint,
    series_position integer CHECK (series_position > 0),
    cover_media_id  bigint,
    content_md      text NOT NULL,
    content_html    text NOT NULL,
    toc             jsonb NOT NULL CHECK (jsonb_typeof(toc) = 'array'),
    reading_minutes integer NOT NULL CHECK (reading_minutes >= 1),
    content_hash    text NOT NULL CHECK (content_hash <> ''),
    -- 처음 발행한 때. 초안으로 되돌리거나 지워도 남으므로 발행되지 않은 글에도 있을 수 있다
    published_at    timestamptz,
    updated_at      timestamptz NOT NULL,
    UNIQUE (blog_id, id),
    UNIQUE (blog_id, number),
    -- 순서를 바꾸는 동안에는 잠시 겹칠 수 있어 SET CONSTRAINTS로 커밋할 때까지 미룰 수 있게 한다
    CONSTRAINT posts_series_position_key
        UNIQUE (blog_id, series_id, series_position) DEFERRABLE INITIALLY IMMEDIATE,
    CONSTRAINT posts_category_fkey
        FOREIGN KEY (blog_id, category_id) REFERENCES categories (blog_id, id) ON DELETE RESTRICT,
    -- SET NULL은 외래 키의 열만 비울 수 있어 series_position이 남는다. 글을 먼저 시리즈에서 빼게 한다
    CONSTRAINT posts_series_fkey
        FOREIGN KEY (blog_id, series_id) REFERENCES series (blog_id, id) ON DELETE RESTRICT,
    CONSTRAINT posts_cover_fkey
        FOREIGN KEY (blog_id, cover_media_id) REFERENCES media (blog_id, id) ON DELETE SET NULL (cover_media_id),
    CONSTRAINT posts_published_check CHECK (status <> 'published' OR published_at IS NOT NULL),
    CONSTRAINT posts_series_check CHECK ((series_id IS NULL) = (series_position IS NULL))
);

CREATE TABLE post_tags (
    blog_id bigint NOT NULL,
    post_id bigint NOT NULL,
    tag_id  bigint NOT NULL,
    PRIMARY KEY (blog_id, post_id, tag_id),
    CONSTRAINT post_tags_post_fkey
        FOREIGN KEY (blog_id, post_id) REFERENCES posts (blog_id, id) ON DELETE CASCADE,
    CONSTRAINT post_tags_tag_fkey
        FOREIGN KEY (blog_id, tag_id) REFERENCES tags (blog_id, id) ON DELETE CASCADE
);

CREATE TABLE navigations (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    blog_id   bigint NOT NULL REFERENCES blogs (id),
    parent_id bigint,
    label     text NOT NULL CHECK (label <> ''),
    url       text CHECK (url <> ''),
    icon      text,
    sort      integer NOT NULL,
    UNIQUE (blog_id, id),
    CONSTRAINT navigations_parent_fkey
        FOREIGN KEY (blog_id, parent_id) REFERENCES navigations (blog_id, id) ON DELETE CASCADE,
    CONSTRAINT navigations_parent_check CHECK (parent_id <> id)
);

-- 완전히 지운 글의 번호. 옛 URL에 계속 410으로 답하는 데 쓴다
CREATE TABLE post_tombstones (
    blog_id   bigint NOT NULL REFERENCES blogs (id),
    number    bigint NOT NULL CHECK (number > 0),
    purged_at timestamptz NOT NULL,
    PRIMARY KEY (blog_id, number)
);

-- Directus에서 가져온 것의 원래 식별자. 다른 블로그의 것을 가리킬 수 없게 종류마다 열과 외래 키를 따로 둔다.
-- 내용이 같은 이미지는 media 하나로 합쳐지므로 media_id는 겹칠 수 있다. 사용자는 블로그에 속하지 않아 user_id만 단독 외래 키다
CREATE TABLE legacy_ids (
    blog_id       bigint NOT NULL REFERENCES blogs (id),
    entity        text NOT NULL
        CHECK (entity IN ('user', 'category', 'tag', 'series', 'post', 'navigation', 'media')),
    directus_id   text NOT NULL CHECK (directus_id <> ''),
    user_id       bigint REFERENCES users (id) ON DELETE CASCADE,
    category_id   bigint,
    tag_id        bigint,
    series_id     bigint,
    post_id       bigint,
    navigation_id bigint,
    media_id      bigint,
    PRIMARY KEY (blog_id, entity, directus_id),
    UNIQUE (blog_id, category_id),
    UNIQUE (blog_id, tag_id),
    UNIQUE (blog_id, series_id),
    UNIQUE (blog_id, post_id),
    UNIQUE (blog_id, navigation_id),
    CONSTRAINT legacy_ids_category_fkey
        FOREIGN KEY (blog_id, category_id) REFERENCES categories (blog_id, id) ON DELETE CASCADE,
    CONSTRAINT legacy_ids_tag_fkey
        FOREIGN KEY (blog_id, tag_id) REFERENCES tags (blog_id, id) ON DELETE CASCADE,
    CONSTRAINT legacy_ids_series_fkey
        FOREIGN KEY (blog_id, series_id) REFERENCES series (blog_id, id) ON DELETE CASCADE,
    CONSTRAINT legacy_ids_post_fkey
        FOREIGN KEY (blog_id, post_id) REFERENCES posts (blog_id, id) ON DELETE CASCADE,
    CONSTRAINT legacy_ids_navigation_fkey
        FOREIGN KEY (blog_id, navigation_id) REFERENCES navigations (blog_id, id) ON DELETE CASCADE,
    CONSTRAINT legacy_ids_media_fkey
        FOREIGN KEY (blog_id, media_id) REFERENCES media (blog_id, id) ON DELETE CASCADE,
    -- entity에 맞는 열 하나만 채운다
    CONSTRAINT legacy_ids_user_check CHECK ((entity = 'user') = (user_id IS NOT NULL)),
    CONSTRAINT legacy_ids_category_check CHECK ((entity = 'category') = (category_id IS NOT NULL)),
    CONSTRAINT legacy_ids_tag_check CHECK ((entity = 'tag') = (tag_id IS NOT NULL)),
    CONSTRAINT legacy_ids_series_check CHECK ((entity = 'series') = (series_id IS NOT NULL)),
    CONSTRAINT legacy_ids_post_check CHECK ((entity = 'post') = (post_id IS NOT NULL)),
    CONSTRAINT legacy_ids_navigation_check CHECK ((entity = 'navigation') = (navigation_id IS NOT NULL)),
    CONSTRAINT legacy_ids_media_check CHECK ((entity = 'media') = (media_id IS NOT NULL))
);

-- +goose Down
DROP TABLE legacy_ids;
DROP TABLE post_tombstones;
DROP TABLE navigations;
DROP TABLE post_tags;
DROP TABLE posts;
DROP TABLE series;
DROP TABLE tags;
DROP TABLE categories;
DROP TABLE media;
DROP TABLE blogs;
DROP TABLE users;
