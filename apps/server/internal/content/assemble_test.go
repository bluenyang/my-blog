package content

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/bluenyang/my-blog/apps/server/internal/store/db"
)

func TestCountCategory(t *testing.T) {
	for _, tt := range []struct {
		name    string
		parents map[int64]int64
		want    [4]int
	}{
		{"하위 포함", map[int64]int64{3: 2, 2: 1}, [4]int{2, 2, 1, 0}},
		{"순환", map[int64]int64{3: 2, 2: 1, 1: 2}, [4]int{2, 2, 1, 0}},
		{"상위 없음", nil, [4]int{0, 1, 1, 0}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			categories := map[int64]*PublicCategory{1: {}, 2: {}, 3: {}, 4: {}}
			countCategory(categories, tt.parents, 2)
			countCategory(categories, tt.parents, 3)
			for i, want := range tt.want {
				if got := categories[int64(i+1)].PostCount; got != want {
					t.Errorf("category %d = %d, want %d", i+1, got, want)
				}
			}
		})
	}
}

func TestLicense(t *testing.T) {
	if license(db.Blog{}) != nil {
		t.Fatal("disabled license")
	}
	for _, tt := range []struct {
		commercial         bool
		policy, code, path string
	}{
		{true, "allow", "CC BY 4.0", "by"},
		{true, "shareAlike", "CC BY-SA 4.0", "by-sa"},
		{true, "noDerivative", "CC BY-ND 4.0", "by-nd"},
		{false, "allow", "CC BY-NC 4.0", "by-nc"},
		{false, "shareAlike", "CC BY-NC-SA 4.0", "by-nc-sa"},
		{false, "noDerivative", "CC BY-NC-ND 4.0", "by-nc-nd"},
	} {
		got := license(db.Blog{CclEnabled: true, CommercialUse: tt.commercial, ChangePolicy: tt.policy})
		if got.Code != tt.code || got.URL != "https://creativecommons.org/licenses/"+tt.path+"/4.0/" {
			t.Errorf("%s: %+v", tt.code, got)
		}
	}
}

func TestCoversNeverFallBackToOriginal(t *testing.T) {
	for _, tt := range []struct {
		name, mime, variants string
		ok                   bool
	}{
		{"SVG", "image/svg+xml", "[]", true},
		{"GIF", "image/gif", "[]", true},
		{"변형본 없는 PNG", "image/png", "[]", false},
		{"깨진 변형본", "image/png", "{", false},
	} {
		rows := snapshotRows{covers: []db.Medium{{ID: 1, Key: "k", Mime: tt.mime, Variants: []byte(tt.variants)}}}
		if _, err := rows.assemble("https://media.example.com"); (err == nil) != tt.ok {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
}

func TestSnapshotLinks(t *testing.T) {
	rows := snapshotRows{
		categories: []db.Category{{ID: 1}},
		series:     []db.Series{{ID: 1}},
	}
	for _, n := range []int32{3, 2, 1} {
		rows.posts = append(rows.posts, db.Post{
			Number: int64(n), CategoryID: 1, Toc: []byte("[]"),
			SeriesID:       pgtype.Int8{Int64: 1, Valid: true},
			SeriesPosition: pgtype.Int4{Int32: n, Valid: true},
		})
	}
	s, err := rows.assemble("")
	if err != nil {
		t.Fatal(err)
	}
	p := s.Posts[1]
	if p.Previous != &s.Posts[2].PostSummary || p.Next != &s.Posts[0].PostSummary ||
		s.Posts[0].Next != nil || s.Posts[2].Previous != nil {
		t.Fatal("unexpected previous or next post")
	}
	if p.Series == nil || p.Series.PostCount != 3 || len(p.SeriesPosts) != 3 ||
		p.SeriesPosts[0].Number != 1 || p.SeriesPosts[1].Number != 2 || p.SeriesPosts[2].Number != 3 {
		t.Fatalf("series = %+v", p.SeriesPosts)
	}
}
