package importer

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/bluenyang/my-blog/apps/server/internal/directus"
	"github.com/bluenyang/my-blog/apps/server/internal/media"
	"github.com/bluenyang/my-blog/apps/server/internal/render"
	"github.com/bluenyang/my-blog/apps/server/internal/store/db"
)

// writer는 트랜잭션 하나에서 블로그 하나를 쓴다.
type writer struct {
	ctx     context.Context
	tx      pgx.Tx
	q       *db.Queries
	blogID  int64
	content *content
	report  Report

	// legacy는 종류마다 Directus의 식별자로 DB의 id를 찾는다.
	legacy map[string]map[string]int64
	// changed는 밖에 보이는 것이 하나라도 달라졌는지다.
	changed bool

	// 앞에서 저장한 것의 id. 키는 Directus의 식별자다.
	users, media, categories, tags, series map[string]int64
}

func (w *writer) run() error {
	if err := w.q.LockImports(w.ctx); err != nil {
		return fmt.Errorf("lock imports: %w", err)
	}
	blog, exists, err := findBlog(w.ctx, w.q, w.content.blog.Slug)
	if err != nil {
		return err
	}
	// 이미지 키에 이미 이 id를 썼다
	if blog.ID != w.blogID {
		return errors.New("another blog was created while copying images, run the import again")
	}
	if err := w.loadLegacy(); err != nil {
		return err
	}
	if !exists {
		if err := w.insertBlog(); err != nil {
			return err
		}
		w.changed = true
	}
	if err := w.syncUsers(); err != nil {
		return err
	}
	if err := w.syncMedia(); err != nil {
		return err
	}
	if err := w.syncContent(); err != nil {
		return err
	}
	return w.finishBlog(blog, exists)
}

func (w *writer) loadLegacy() error {
	rows, err := w.q.ListLegacyIDs(w.ctx, w.blogID)
	if err != nil {
		return fmt.Errorf("list legacy ids: %w", err)
	}
	w.legacy = map[string]map[string]int64{}
	for _, row := range rows {
		if w.legacy[row.Entity] == nil {
			w.legacy[row.Entity] = map[string]int64{}
		}
		w.legacy[row.Entity][row.DirectusID] = linkedID(row)
	}
	return nil
}

func (w *writer) insertBlog() error {
	b := w.content.blog
	if err := w.q.InsertBlog(w.ctx, db.InsertBlogParams{
		ID: w.blogID, Slug: b.Slug, Title: b.Title, Description: b.Description, PublicUrl: b.PublicUrl,
		CclEnabled: b.CclEnabled, CommercialUse: b.CommercialUse, ChangePolicy: b.ChangePolicy, LicenseNote: b.LicenseNote,
	}); err != nil {
		return fmt.Errorf("insert blog %q: %w", b.Slug, err)
	}
	return nil
}

// finishBlog는 블로그 정보를 고치고, 밖에 보이는 것이 달라졌으면 콘텐츠 버전을 한 번 올린다.
func (w *writer) finishBlog(old db.Blog, exists bool) error {
	b := w.content.blog
	b.ID = w.blogID
	b.ContentVersion = old.ContentVersion
	b.NextPostNumber = old.NextPostNumber
	if exists && b != old {
		w.changed = true
	}
	if w.changed {
		b.ContentVersion++
	}
	b.NextPostNumber = max(old.NextPostNumber, w.content.maxNumber+1)
	w.report.Blog, w.report.Changed, w.report.ContentVersion = b.Slug, w.changed, b.ContentVersion
	if b != old {
		if err := w.q.UpdateBlog(w.ctx, db.UpdateBlogParams{
			ID: b.ID, Title: b.Title, Description: b.Description, PublicUrl: b.PublicUrl, CclEnabled: b.CclEnabled,
			CommercialUse: b.CommercialUse, ChangePolicy: b.ChangePolicy, LicenseNote: b.LicenseNote,
			ContentVersion: b.ContentVersion, NextPostNumber: b.NextPostNumber,
		}); err != nil {
			return fmt.Errorf("update blog %q: %w", b.Slug, err)
		}
	}
	if !exists {
		// 되돌릴 수 없는 일이라 마지막에 한다
		if err := w.q.UseBlogID(w.ctx, w.blogID); err != nil {
			return fmt.Errorf("use blog id: %w", err)
		}
	}
	return nil
}

func (w *writer) syncUsers() error {
	rows, err := w.q.ListImportedUsers(w.ctx, w.blogID)
	if err != nil {
		return fmt.Errorf("list users: %w", err)
	}
	k := &kind[directus.User, db.User]{
		entity: "user", want: w.content.users, rows: rows,
		source: func(u directus.User) (directusID, key string) { return u.ID, "" },
		stored: func(r db.User) (id int64, key string) { return r.ID, "" },
		build: func(u directus.User, id int64) db.User {
			avatar := w.content.avatars[u.ID]
			return db.User{ID: id, Nickname: nickname(u), AvatarKey: text(&avatar)}
		},
		equal: same[db.User],
		insert: func(r db.User) (int64, error) {
			return w.q.InsertUser(w.ctx, db.InsertUserParams{Nickname: r.Nickname, AvatarKey: r.AvatarKey})
		},
		update: func(r db.User) error {
			return w.q.UpdateUser(w.ctx, db.UpdateUserParams(r))
		},
	}
	m := match(k, w.legacy["user"])
	w.users = m.ids
	w.report.Users, err = apply(w, k, m, nil)
	return err
}

// syncMedia는 이미지를 내용 해시로 짝짓는다. 쓰지 않게 된 이미지도 지우지 않는다.
func (w *writer) syncMedia() error {
	rows, err := w.q.ListMedia(w.ctx, w.blogID)
	if err != nil {
		return fmt.Errorf("list media: %w", err)
	}
	byHash := make(map[string]db.Medium, len(rows))
	for _, row := range rows {
		byHash[row.ContentHash] = row
	}
	w.media = make(map[string]int64, len(w.content.images))
	saved := map[string]int64{}
	count := Count{}
	for directusID, image := range w.content.images {
		id, done := saved[image.Hash]
		if !done {
			if id, err = w.saveMedia(image, byHash, &count); err != nil {
				return err
			}
			saved[image.Hash] = id
			count.Source++
		}
		w.media[directusID] = id
		if old, ok := w.legacy["media"][directusID]; !ok || old != id {
			if err := w.link("media", directusID, id); err != nil {
				return err
			}
		}
	}
	w.report.Media = count
	w.changed = w.changed || count.Created+count.Updated > 0
	return nil
}

func (w *writer) saveMedia(image media.Image, byHash map[string]db.Medium, count *Count) (int64, error) {
	row, exists := byHash[image.Hash]
	if exists {
		old, err := imageOf(row)
		if err != nil {
			return 0, err
		}
		if reflect.DeepEqual(old, normalized(image)) {
			count.Unchanged++
			return row.ID, nil
		}
	}
	variants, err := json.Marshal(normalized(image).Variants)
	if err != nil {
		return 0, fmt.Errorf("encode variants: %w", err)
	}
	width, height := toInt32(image.Width), toInt32(image.Height)
	if exists {
		count.Updated++
		err = w.q.UpdateMedia(w.ctx, db.UpdateMediaParams{
			BlogID: w.blogID, ID: row.ID, Key: image.Key, Mime: image.MIME, Width: width, Height: height, Variants: variants,
		})
	} else {
		count.Created++
		row.ID, err = w.q.InsertMedia(w.ctx, db.InsertMediaParams{
			BlogID: w.blogID, Key: image.Key, ContentHash: image.Hash, Mime: image.MIME, Width: width, Height: height, Variants: variants,
		})
	}
	if err != nil {
		return 0, fmt.Errorf("save media %s: %w", image.Key, err)
	}
	return row.ID, nil
}

// normalized는 변형본이 없는 것을 DB에서 읽은 것과 같게 빈 배열로 둔다.
func normalized(image media.Image) media.Image {
	if image.Variants == nil {
		image.Variants = []media.Variant{}
	}
	return image
}

// syncContent는 분류와 글을 쓴다. 글이 가리키는 것을 먼저 만들고, 지울 것은 글을 고친 뒤에 지운다.
func (w *writer) syncContent() error {
	posts, err := w.postKind()
	if err != nil {
		return err
	}
	matchedPosts := match(posts, w.legacy["post"])
	left := w.leftPosts(posts.rows, matchedPosts.orphans)
	inUse, err := w.inUse(left)
	if err != nil {
		return err
	}
	removeCategories, err := w.syncCategories(inUse.categories)
	if err != nil {
		return err
	}
	removeTags, err := w.syncTags(inUse.tags)
	if err != nil {
		return err
	}
	removeSeries, err := w.syncSeries(inUse.series)
	if err != nil {
		return err
	}
	if err := w.syncNavigations(); err != nil {
		return err
	}
	if err := w.syncPosts(posts, matchedPosts, left); err != nil {
		return err
	}
	if len(removeCategories) > 0 {
		if err := w.q.DeleteCategories(w.ctx, db.DeleteCategoriesParams{BlogID: w.blogID, Ids: removeCategories}); err != nil {
			return fmt.Errorf("delete categories: %w", err)
		}
	}
	if len(removeTags) > 0 {
		if err := w.q.DeleteTags(w.ctx, db.DeleteTagsParams{BlogID: w.blogID, Ids: removeTags}); err != nil {
			return fmt.Errorf("delete tags: %w", err)
		}
	}
	if len(removeSeries) > 0 {
		if err := w.q.DeleteSeries(w.ctx, db.DeleteSeriesParams{BlogID: w.blogID, Ids: removeSeries}); err != nil {
			return fmt.Errorf("delete series: %w", err)
		}
	}
	return nil
}

// leftPost는 이번에 가져오지 않지만 DB에 남아 있는 글이다.
type leftPost struct {
	old, row db.Post
}

// leftPosts는 DB에만 있는 글을 어떻게 할지 정한다. Directus에서 사라진 글은 그대로 두고 보고만 한다.
// 사라지지 않고 공개만 그만둔 글은 계속 보이면 안 되므로 초안으로 내린다.
func (w *writer) leftPosts(rows []db.Post, orphans []int64) []*leftPost {
	hidden := map[int64]bool{}
	for _, p := range w.content.skipped {
		if id, ok := w.legacy["post"][p.ID]; ok {
			hidden[id] = true
		}
	}
	imported := w.importedRows("post")
	var left []*leftPost
	for _, row := range rows {
		if !slices.Contains(orphans, row.ID) {
			continue
		}
		p := &leftPost{old: row, row: row}
		if hidden[row.ID] {
			if row.Status == "published" {
				w.report.HiddenPosts = append(w.report.HiddenPosts, row.Number)
			}
			p.row.Status, p.row.SeriesID, p.row.SeriesPosition = "draft", pgtype.Int8{}, pgtype.Int4{}
		} else if imported[row.ID] {
			w.report.MissingPosts = append(w.report.MissingPosts, row.Number)
		}
		left = append(left, p)
	}
	return left
}

// importedRows는 가져오기로 만든 행이다. blogd에서 직접 만든 것은 지우지 않는다.
func (w *writer) importedRows(entity string) map[int64]bool {
	rows := map[int64]bool{}
	for _, id := range w.legacy[entity] {
		rows[id] = true
	}
	return rows
}

type references struct{ categories, tags, series map[int64]bool }

// inUse는 남아 있는 글이 가리켜 지울 수 없는 것이다.
func (w *writer) inUse(left []*leftPost) (references, error) {
	use := references{categories: map[int64]bool{}, tags: map[int64]bool{}, series: map[int64]bool{}}
	tags, err := w.postTags()
	if err != nil {
		return use, err
	}
	for _, p := range left {
		use.categories[p.row.CategoryID] = true
		if p.row.SeriesID.Valid {
			use.series[p.row.SeriesID.Int64] = true
		}
		for _, id := range tags[p.row.ID] {
			use.tags[id] = true
		}
	}
	return use, nil
}

// postTags는 글마다 붙은 태그의 id를 작은 것부터 준다.
func (w *writer) postTags() (map[int64][]int64, error) {
	rows, err := w.q.ListPostTags(w.ctx, w.blogID)
	if err != nil {
		return nil, fmt.Errorf("list post tags: %w", err)
	}
	tags := map[int64][]int64{}
	for _, row := range rows {
		tags[row.PostID] = append(tags[row.PostID], row.TagID)
	}
	for _, ids := range tags {
		slices.Sort(ids)
	}
	return tags, nil
}

// removable은 Directus에서 사라진 것 중 지워도 되는 것을 고른다. 남길 것의 이름은 보고서에 적는다.
func (w *writer) removable(entity string, orphans []int64, inUse map[int64]bool, name func(id int64) string) []int64 {
	imported := w.importedRows(entity)
	var remove []int64
	for _, id := range orphans {
		switch {
		case inUse[id]:
			w.report.Kept = append(w.report.Kept, entity+" "+name(id))
		case imported[id]:
			remove = append(remove, id)
		}
	}
	return remove
}

func (w *writer) syncCategories(inUse map[int64]bool) (remove []int64, err error) {
	rows, err := w.q.ListCategories(w.ctx, w.blogID)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	byID := make(map[int64]db.Category, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	k := &kind[directus.Category, db.Category]{
		entity: "category", want: w.content.categories, rows: rows,
		source: func(c directus.Category) (directusID, key string) { return c.ID, c.Slug },
		stored: func(r db.Category) (id int64, key string) { return r.ID, r.Slug },
		build: func(c directus.Category, id int64) db.Category {
			return db.Category{
				ID: id, BlogID: w.blogID, ParentID: ref(w.categories, c.ParentID),
				Slug: c.Slug, Name: c.Name, Icon: text(c.Icon), Sort: number(c.Sort),
			}
		},
		equal: same[db.Category],
		insert: func(r db.Category) (int64, error) {
			return w.q.InsertCategory(w.ctx, db.InsertCategoryParams{
				BlogID: r.BlogID, ParentID: r.ParentID, Slug: r.Slug, Name: r.Name, Icon: r.Icon, Sort: r.Sort,
			})
		},
		update: func(r db.Category) error {
			return w.q.UpdateCategory(w.ctx, db.UpdateCategoryParams{
				BlogID: r.BlogID, ID: r.ID, ParentID: r.ParentID, Slug: r.Slug, Name: r.Name, Icon: r.Icon, Sort: r.Sort,
			})
		},
		park: func(ids []int64) error {
			return w.q.ParkCategories(w.ctx, db.ParkCategoriesParams{BlogID: w.blogID, Ids: ids})
		},
	}
	m := match(k, w.legacy["category"])
	w.categories = m.ids
	// 남길 분류의 상위도 남겨야 한다
	for id := range inUse {
		for row := byID[id]; row.ParentID.Valid && !inUse[row.ParentID.Int64]; row = byID[row.ParentID.Int64] {
			inUse[row.ParentID.Int64] = true
		}
	}
	remove = w.removable(k.entity, m.orphans, inUse, func(id int64) string { return byID[id].Slug })
	w.report.Categories, err = apply(w, k, m, remove)
	return remove, err
}

func (w *writer) syncTags(inUse map[int64]bool) (remove []int64, err error) {
	rows, err := w.q.ListTags(w.ctx, w.blogID)
	if err != nil {
		return nil, fmt.Errorf("list tags: %w", err)
	}
	k := &kind[directus.Tag, db.Tag]{
		entity: "tag", want: w.content.tags, rows: rows,
		source: func(t directus.Tag) (directusID, key string) { return t.ID, t.Slug },
		stored: func(r db.Tag) (id int64, key string) { return r.ID, r.Slug },
		build: func(t directus.Tag, id int64) db.Tag {
			return db.Tag{ID: id, BlogID: w.blogID, Slug: t.Slug, Name: t.Name}
		},
		equal: same[db.Tag],
		insert: func(r db.Tag) (int64, error) {
			return w.q.InsertTag(w.ctx, db.InsertTagParams{BlogID: r.BlogID, Slug: r.Slug, Name: r.Name})
		},
		update: func(r db.Tag) error {
			return w.q.UpdateTag(w.ctx, db.UpdateTagParams{BlogID: r.BlogID, ID: r.ID, Slug: r.Slug, Name: r.Name})
		},
		park: func(ids []int64) error {
			return w.q.ParkTags(w.ctx, db.ParkTagsParams{BlogID: w.blogID, Ids: ids})
		},
	}
	m := match(k, w.legacy["tag"])
	w.tags = m.ids
	remove = w.removable(k.entity, m.orphans, inUse, func(id int64) string {
		return rows[slices.IndexFunc(rows, func(r db.Tag) bool { return r.ID == id })].Slug
	})
	w.report.Tags, err = apply(w, k, m, remove)
	return remove, err
}

func (w *writer) syncSeries(inUse map[int64]bool) (remove []int64, err error) {
	rows, err := w.q.ListSeries(w.ctx, w.blogID)
	if err != nil {
		return nil, fmt.Errorf("list series: %w", err)
	}
	k := &kind[directus.Series, db.Series]{
		entity: "series", want: w.content.series, rows: rows,
		source: func(s directus.Series) (directusID, key string) { return s.ID, s.Slug },
		stored: func(r db.Series) (id int64, key string) { return r.ID, r.Slug },
		build: func(s directus.Series, id int64) db.Series {
			return db.Series{
				ID: id, BlogID: w.blogID, Slug: s.Slug, Name: s.Name,
				Description: deref(s.Description), CoverMediaID: ref(w.media, s.Thumbnail),
			}
		},
		// Directus의 시리즈에는 아이콘이 없다
		equal: func(a, b db.Series) bool { a.Icon = b.Icon; return a == b },
		insert: func(r db.Series) (int64, error) {
			return w.q.InsertSeries(w.ctx, db.InsertSeriesParams{
				BlogID: r.BlogID, Slug: r.Slug, Name: r.Name, Description: r.Description, CoverMediaID: r.CoverMediaID,
			})
		},
		update: func(r db.Series) error {
			return w.q.UpdateSeries(w.ctx, db.UpdateSeriesParams{
				BlogID: r.BlogID, ID: r.ID, Slug: r.Slug, Name: r.Name, Description: r.Description, CoverMediaID: r.CoverMediaID,
			})
		},
		park: func(ids []int64) error {
			return w.q.ParkSeries(w.ctx, db.ParkSeriesParams{BlogID: w.blogID, Ids: ids})
		},
	}
	m := match(k, w.legacy["series"])
	w.series = m.ids
	remove = w.removable(k.entity, m.orphans, inUse, func(id int64) string {
		return rows[slices.IndexFunc(rows, func(r db.Series) bool { return r.ID == id })].Slug
	})
	w.report.Series, err = apply(w, k, m, remove)
	return remove, err
}

func (w *writer) syncNavigations() error {
	rows, err := w.q.ListNavigations(w.ctx, w.blogID)
	if err != nil {
		return fmt.Errorf("list navigations: %w", err)
	}
	var ids map[string]int64
	k := &kind[directus.Navigation, db.Navigation]{
		entity: "navigation", want: w.content.navigations, rows: rows,
		// 겹쳐도 되는 이름뿐이라 식별자로만 짝짓는다
		source: func(n directus.Navigation) (directusID, key string) { return n.ID, "" },
		stored: func(r db.Navigation) (id int64, key string) { return r.ID, "" },
		build: func(n directus.Navigation, id int64) db.Navigation {
			return db.Navigation{
				ID: id, BlogID: w.blogID, ParentID: ref(ids, n.ParentID),
				Label: n.Label, Url: text(n.URL), Icon: text(n.Icon), Sort: number(n.Sort),
			}
		},
		equal: same[db.Navigation],
		insert: func(r db.Navigation) (int64, error) {
			return w.q.InsertNavigation(w.ctx, db.InsertNavigationParams{
				BlogID: r.BlogID, ParentID: r.ParentID, Label: r.Label, Url: r.Url, Icon: r.Icon, Sort: r.Sort,
			})
		},
		update: func(r db.Navigation) error {
			return w.q.UpdateNavigation(w.ctx, db.UpdateNavigationParams{
				BlogID: r.BlogID, ID: r.ID, ParentID: r.ParentID, Label: r.Label, Url: r.Url, Icon: r.Icon, Sort: r.Sort,
			})
		},
	}
	m := match(k, w.legacy["navigation"])
	ids = m.ids
	remove := w.removable(k.entity, m.orphans, nil, nil)
	if w.report.Navigations, err = apply(w, k, m, remove); err != nil || len(remove) == 0 {
		return err
	}
	if err := w.q.DeleteNavigations(w.ctx, db.DeleteNavigationsParams{BlogID: w.blogID, Ids: remove}); err != nil {
		return fmt.Errorf("delete navigations: %w", err)
	}
	return nil
}

// postKind는 글의 쿼리를 묶는다. build는 글이 가리키는 것을 모두 저장한 뒤에 syncPosts가 채운다.
func (w *writer) postKind() (*kind[*post, db.Post], error) {
	rows, err := w.q.ListPosts(w.ctx, w.blogID)
	if err != nil {
		return nil, fmt.Errorf("list posts: %w", err)
	}
	return &kind[*post, db.Post]{
		entity: "post", want: w.content.posts, rows: rows,
		source: func(p *post) (directusID, key string) { return p.ID, strconv.FormatInt(p.Number, 10) },
		stored: func(r db.Post) (id int64, key string) { return r.ID, strconv.FormatInt(r.Number, 10) },
		equal:  samePost,
		insert: func(r db.Post) (int64, error) {
			return w.q.InsertPost(w.ctx, db.InsertPostParams{
				BlogID: r.BlogID, Number: r.Number, Slug: r.Slug, Title: r.Title, Summary: r.Summary,
				Status: r.Status, Visibility: r.Visibility, AuthorID: r.AuthorID, CategoryID: r.CategoryID,
				SeriesID: r.SeriesID, SeriesPosition: r.SeriesPosition, CoverMediaID: r.CoverMediaID,
				ContentMd: r.ContentMd, ContentHtml: r.ContentHtml, Toc: r.Toc, ReadingMinutes: r.ReadingMinutes,
				ContentHash: r.ContentHash, PublishedAt: r.PublishedAt, UpdatedAt: r.UpdatedAt,
			})
		},
		update: w.updatePost,
		park: func(ids []int64) error {
			return w.q.ParkPosts(w.ctx, db.ParkPostsParams{BlogID: w.blogID, Ids: ids})
		},
	}, nil
}

func (w *writer) updatePost(r db.Post) error {
	return w.q.UpdatePost(w.ctx, db.UpdatePostParams{
		BlogID: r.BlogID, ID: r.ID, Number: r.Number, Slug: r.Slug, Title: r.Title, Summary: r.Summary,
		Status: r.Status, Visibility: r.Visibility, AuthorID: r.AuthorID, CategoryID: r.CategoryID,
		SeriesID: r.SeriesID, SeriesPosition: r.SeriesPosition, CoverMediaID: r.CoverMediaID,
		ContentMd: r.ContentMd, ContentHtml: r.ContentHtml, Toc: r.Toc, ReadingMinutes: r.ReadingMinutes,
		ContentHash: r.ContentHash, PublishedAt: r.PublishedAt, UpdatedAt: r.UpdatedAt,
	})
}

func (w *writer) syncPosts(k *kind[*post, db.Post], m matched, left []*leftPost) error {
	if err := w.checkTombstones(); err != nil {
		return err
	}
	// 순번을 서로 바꾸는 동안에는 겹칠 수 있다. 커밋할 때 확인한다
	if _, err := w.tx.Exec(w.ctx, "SET CONSTRAINTS posts_series_position_key DEFERRED"); err != nil {
		return fmt.Errorf("defer series positions: %w", err)
	}
	positions := w.seriesPositions(left)
	var encodeErr error
	k.build = func(p *post, id int64) db.Post {
		row, err := w.buildPost(p, id, positions[p])
		encodeErr = errors.Join(encodeErr, err)
		return row
	}
	tags, err := w.postTags()
	if err != nil {
		return err
	}
	if w.report.Posts, err = apply(w, k, m, nil); err != nil {
		return err
	}
	if encodeErr != nil {
		return encodeErr
	}
	for _, p := range left {
		if samePost(p.old, p.row) {
			continue
		}
		if err := w.updatePost(p.row); err != nil {
			return fmt.Errorf("update post %d: %w", p.row.Number, err)
		}
		w.changed = true
	}
	for _, p := range k.want {
		if err := w.syncPostTags(p, m.ids[p.ID], tags); err != nil {
			return err
		}
	}
	return nil
}

// checkTombstones는 완전히 지운 글의 번호를 다시 쓰지 않는지 본다. 그 번호는 계속 410이어야 한다.
func (w *writer) checkTombstones() error {
	numbers, err := w.q.ListTombstones(w.ctx, w.blogID)
	if err != nil {
		return fmt.Errorf("list tombstones: %w", err)
	}
	var problems []string
	for _, p := range w.content.posts {
		if slices.Contains(numbers, p.Number) {
			problems = append(problems, fmt.Sprintf("post %d: this number was purged", p.Number))
		}
	}
	return problemsError(problems)
}

// seriesPositions는 시리즈마다 발행한 순서로 순번을 매긴다. Directus에는 순번이 없다.
// Directus에서 사라졌지만 남겨 둔 글도 함께 센다. 빼면 새로 매긴 순번과 겹친다.
func (w *writer) seriesPositions(left []*leftPost) map[*post]int32 {
	type entry struct {
		at     time.Time
		number int64
		set    func(int32)
	}
	positions := map[*post]int32{}
	entries := map[int64][]entry{}
	for _, p := range w.content.posts {
		if p.series != "" {
			id := w.series[p.series]
			entries[id] = append(entries[id], entry{p.PublishedAt.Time, p.Number, func(n int32) { positions[p] = n }})
		}
	}
	for _, p := range left {
		if p.row.SeriesID.Valid {
			id := p.row.SeriesID.Int64
			entries[id] = append(entries[id], entry{p.row.PublishedAt.Time, p.row.Number, func(n int32) { p.row.SeriesPosition.Int32 = n }})
		}
	}
	for _, list := range entries {
		slices.SortFunc(list, func(a, b entry) int { return cmp.Or(a.at.Compare(b.at), cmp.Compare(a.number, b.number)) })
		position := int32(0)
		for _, e := range list {
			position++
			e.set(position)
		}
	}
	return positions
}

// tocEntry는 posts.toc에 저장하는 모양이다.
type tocEntry struct {
	Anchor string `json:"anchor"`
	Title  string `json:"title"`
	Level  int    `json:"level"`
}

func encodeTOC(headings []render.Heading) ([]byte, error) {
	entries := make([]tocEntry, len(headings))
	for i, h := range headings {
		entries[i] = tocEntry{Anchor: h.Anchor, Title: h.Title, Level: h.Level}
	}
	data, err := json.Marshal(entries)
	if err != nil {
		return nil, fmt.Errorf("encode toc: %w", err)
	}
	return data, nil
}

func (w *writer) buildPost(p *post, id int64, position int32) (db.Post, error) {
	toc, err := encodeTOC(p.rendered.TOC)
	if err != nil {
		return db.Post{}, err
	}
	markdown := deref(p.Content)
	hash := sha256.Sum256([]byte(markdown))
	row := db.Post{
		ID: id, BlogID: w.blogID, Number: p.Number, Slug: p.Slug, Title: p.Title, Summary: text(p.Summary),
		Status: "published", Visibility: "public", AuthorID: w.users[deref(p.AuthorID)], CategoryID: w.categories[p.category],
		CoverMediaID: ref(w.media, p.Thumbnail), ContentMd: markdown, ContentHtml: p.rendered.HTML, Toc: toc,
		ReadingMinutes: toInt32(p.rendered.ReadingMinutes), ContentHash: hex.EncodeToString(hash[:]),
		PublishedAt: timestamp(p.PublishedAt.Time), UpdatedAt: timestamp(p.UpdatedAt.Time),
	}
	if p.series != "" {
		row.SeriesID = pgtype.Int8{Int64: w.series[p.series], Valid: true}
		row.SeriesPosition = pgtype.Int4{Int32: position, Valid: true}
	}
	return row, nil
}

func (w *writer) syncPostTags(p *post, id int64, stored map[int64][]int64) error {
	want := make([]int64, len(p.tags))
	for i, tag := range p.tags {
		want[i] = w.tags[tag]
	}
	slices.Sort(want)
	if slices.Equal(want, stored[id]) {
		return nil
	}
	w.changed = true
	if err := w.q.ClearPostTags(w.ctx, db.ClearPostTagsParams{BlogID: w.blogID, PostID: id}); err != nil {
		return fmt.Errorf("clear tags of post %d: %w", p.Number, err)
	}
	if err := w.q.AddPostTags(w.ctx, db.AddPostTagsParams{BlogID: w.blogID, PostID: id, TagIds: want}); err != nil {
		return fmt.Errorf("add tags of post %d: %w", p.Number, err)
	}
	return nil
}

func same[R comparable](a, b R) bool { return a == b }

// samePost는 DB가 바꿔 저장하는 것(JSON의 공백, 시각의 시간대)을 빼고 비교한다.
func samePost(a, b db.Post) bool {
	if !sameJSON(a.Toc, b.Toc) || !sameTime(a.PublishedAt, b.PublishedAt) || !sameTime(a.UpdatedAt, b.UpdatedAt) {
		return false
	}
	a.Toc, a.PublishedAt, a.UpdatedAt = b.Toc, b.PublishedAt, b.UpdatedAt
	return reflect.DeepEqual(a, b)
}

func sameJSON(a, b []byte) bool {
	if bytes.Equal(a, b) {
		return true
	}
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

func sameTime(a, b pgtype.Timestamptz) bool { return a.Valid == b.Valid && a.Time.Equal(b.Time) }

// timestamp는 PostgreSQL이 저장하는 자리까지만 남겨 다시 읽었을 때와 같게 한다.
func timestamp(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t.Truncate(time.Microsecond), Valid: true}
}

// text는 빈 글자를 없는 것으로 저장한다.
func text(s *string) pgtype.Text {
	return pgtype.Text{String: deref(s), Valid: deref(s) != ""}
}

func number(n *int32) int32 {
	if n == nil {
		return 0
	}
	return *n
}

// toInt32는 DB의 integer에 맞춘다. 크기와 읽는 시간은 앞에서 한도를 확인해 실제로는 잘리지 않는다.
func toInt32(n int) int32 { return int32(max(0, min(n, math.MaxInt32))) }

// ref는 앞에서 저장한 것의 id를 찾는다.
func ref(ids map[string]int64, directusID *string) pgtype.Int8 {
	id, ok := ids[deref(directusID)]
	return pgtype.Int8{Int64: id, Valid: ok}
}

// nickname은 지금 사이트의 RSS처럼 별명이 없으면 이름을 쓴다.
func nickname(u directus.User) string {
	return cmp.Or(deref(u.Nickname), strings.TrimSpace(deref(u.FirstName)+" "+deref(u.LastName)), "익명")
}
