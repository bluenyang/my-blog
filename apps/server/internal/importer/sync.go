package importer

import (
	"fmt"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/bluenyang/my-blog/apps/server/internal/store/db"
)

// kind는 분류, 시리즈, 글처럼 Directus의 식별자로 짝을 찾는 것 한 종류다. W는 원본, R은 DB의 행이다.
type kind[W, R any] struct {
	entity string
	want   []W
	rows   []R
	// byKey면 식별자로 못 찾은 것을 전에 가져온 행의 이름으로도 찾는다. 지우고 같은 이름으로 다시 만든 분류가 그렇다.
	byKey bool
	// source는 원본의 식별자와, 블로그 안에서 겹치지 않는 이름(slug, 번호)을 준다.
	source func(W) (directusID, key string)
	stored func(R) (id int64, key string)
	// build는 이 id로 저장할 행을 만든다. 앞에서 저장한 것을 가리킬 수 있다.
	build  func(W, int64) R
	equal  func(a, b R) bool
	insert func(R) (int64, error)
	update func(R) error
	// park는 고치는 동안 이름이 겹치지 않게 비켜 둔다. 이름이 없는 종류에는 없다.
	park func(ids []int64) error
}

// matched는 원본과 DB의 행을 짝지은 결과다.
type matched struct {
	// ids는 Directus의 식별자로 DB의 id를 찾는다. 새로 만들 것은 아직 없다.
	ids map[string]int64
	// relink는 식별자를 새로 적어야 하는 것이다.
	relink map[string]bool
	// orphans는 짝이 없는 행이다.
	orphans []int64
}

// match는 식별자로, 그래도 못 찾으면 k.byKey일 때만 이름으로 짝을 찾는다.
// blogd에서 직접 만든 행은 이름이 같아도 짝짓지 않는다. conflicts가 알린다.
func match[W, R any](k *kind[W, R], legacy map[string]int64) matched {
	m := matched{ids: map[string]int64{}, relink: map[string]bool{}}
	free := map[int64]bool{}
	imported := map[int64]bool{}
	for _, id := range legacy {
		imported[id] = true
	}
	byKey := map[string]int64{}
	for _, row := range k.rows {
		id, key := k.stored(row)
		free[id] = true
		if key != "" {
			byKey[key] = id
		}
	}
	for _, w := range k.want {
		directusID, _ := k.source(w)
		if id, ok := legacy[directusID]; ok {
			m.ids[directusID] = id
			delete(free, id)
		}
	}
	for _, w := range k.want {
		directusID, key := k.source(w)
		if _, ok := m.ids[directusID]; ok {
			continue
		}
		m.relink[directusID] = true
		if id, ok := byKey[key]; ok && k.byKey && free[id] && imported[id] {
			m.ids[directusID] = id
			delete(free, id)
		}
	}
	m.orphans = slices.Sorted(maps.Keys(free))
	return m
}

// step은 한 종류를 어떻게 쓸지 정해 둔 것이다.
type step[W, R any] struct {
	kind *kind[W, R]
	matched
	// remove는 글을 고친 뒤에 지울 행이다. 짝이 없는 행 중 여기 없는 것은 남긴다.
	remove []int64
}

// conflicts는 남겨 둘 행의 이름을 가져올 것이 쓰려는 곳을 찾는다. 어느 쪽이 맞는지는 사람이 정해야 한다.
func (s *step[W, R]) conflicts(w *writer) (problems []string) {
	wanted := map[string]bool{}
	for _, item := range s.kind.want {
		_, key := s.kind.source(item)
		wanted[key] = true
	}
	originals := w.originals(s.kind.entity)
	for _, row := range s.kind.rows {
		id, key := s.kind.stored(row)
		if !wanted[key] || !slices.Contains(s.orphans, id) || slices.Contains(s.remove, id) {
			continue
		}
		origin := "written in blogd"
		if directusID, ok := originals[id]; ok {
			origin = "directus id " + directusID
		}
		problems = append(problems, fmt.Sprintf("%s %s: already used by another %s that stays in blogd (%s)",
			s.kind.entity, key, s.kind.entity, origin))
	}
	return problems
}

// apply는 달라진 것만 쓴다. 지우는 것은 세기만 한다.
func (s *step[W, R]) apply(w *writer) (Count, error) {
	k, m, remove := s.kind, s.matched, s.remove
	rows := make(map[int64]R, len(k.rows))
	for _, row := range k.rows {
		id, _ := k.stored(row)
		rows[id] = row
	}
	if k.park != nil {
		parked := slices.Clone(remove)
		for _, item := range k.want {
			directusID, key := k.source(item)
			if id, ok := m.ids[directusID]; ok {
				if _, old := k.stored(rows[id]); old != key {
					parked = append(parked, id)
				}
			}
		}
		if len(parked) > 0 {
			if err := k.park(parked); err != nil {
				return Count{}, fmt.Errorf("park %s: %w", k.entity, err)
			}
		}
	}

	count := Count{Source: len(k.want), Removed: len(remove)}
	for _, item := range k.want {
		directusID, key := k.source(item)
		id, exists := m.ids[directusID]
		row := k.build(item, id)
		switch {
		case !exists:
			var err error
			if id, err = k.insert(row); err != nil {
				return Count{}, fmt.Errorf("insert %s %q: %w", k.entity, key, err)
			}
			m.ids[directusID] = id
			count.Created++
		case !k.equal(rows[id], row):
			if err := k.update(row); err != nil {
				return Count{}, fmt.Errorf("update %s %q: %w", k.entity, key, err)
			}
			count.Updated++
		default:
			count.Unchanged++
		}
		if m.relink[directusID] {
			if err := w.link(k.entity, directusID, id); err != nil {
				return Count{}, err
			}
		}
	}
	w.changed = w.changed || count.Created+count.Updated+count.Removed > 0
	return count, nil
}

// link는 Directus의 식별자를 DB의 행에 잇는다. 행을 다른 식별자가 쓰고 있었으면 그것을 지운다.
func (w *writer) link(entity, directusID string, id int64) error {
	// 이미지는 내용이 같으면 합쳐지므로 식별자 여러 개가 한 행을 가리켜도 된다
	if entity != "media" {
		for old, rowID := range w.legacy[entity] {
			if rowID != id || old == directusID {
				continue
			}
			if err := w.q.DeleteLegacyID(w.ctx, db.DeleteLegacyIDParams{BlogID: w.blogID, Entity: entity, DirectusID: old}); err != nil {
				return fmt.Errorf("unlink %s %s: %w", entity, old, err)
			}
		}
	}
	params := db.PutLegacyIDParams{BlogID: w.blogID, Entity: entity, DirectusID: directusID}
	value := pgtype.Int8{Int64: id, Valid: true}
	switch entity {
	case "user":
		params.UserID = value
	case "category":
		params.CategoryID = value
	case "tag":
		params.TagID = value
	case "series":
		params.SeriesID = value
	case "post":
		params.PostID = value
	case "navigation":
		params.NavigationID = value
	case "media":
		params.MediaID = value
	}
	if err := w.q.PutLegacyID(w.ctx, params); err != nil {
		return fmt.Errorf("link %s %s: %w", entity, directusID, err)
	}
	return nil
}

// linkedID는 그 줄이 가리키는 행이다. entity에 맞는 열 하나만 차 있다.
func linkedID(row db.LegacyID) int64 {
	for _, id := range []pgtype.Int8{
		row.UserID, row.CategoryID, row.TagID, row.SeriesID, row.PostID, row.NavigationID, row.MediaID,
	} {
		if id.Valid {
			return id.Int64
		}
	}
	return 0
}
