package importer

import (
	"cmp"
	"fmt"
	"io"
	"strings"
	"unicode"
)

// Count는 한 종류를 어떻게 했는지 센다.
type Count struct {
	Source    int `json:"source"`
	Created   int `json:"created"`
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
	Removed   int `json:"removed"`
}

// Report는 가져오기의 결과다.
type Report struct {
	Blog string `json:"blog"`
	// Changed는 밖에 보이는 것이 달라졌는지다. 그때만 ContentVersion이 오른다.
	Changed        bool  `json:"changed"`
	ContentVersion int64 `json:"contentVersion"`
	Posts          Count `json:"posts"`
	Categories     Count `json:"categories"`
	Tags           Count `json:"tags"`
	Series         Count `json:"series"`
	Navigations    Count `json:"navigations"`
	Users          Count `json:"users"`
	Media          Count `json:"media"`
	// Uploaded는 저장소에 새로 올린 파일 수다. 변형본도 센다.
	Uploaded int `json:"uploaded"`
	// SkippedPosts는 발행되지 않았거나 공개가 아니어서 가져오지 않은 글이다.
	SkippedPosts []SkippedPost `json:"skippedPosts"`
	// HiddenPosts는 전에 가져왔지만 이제 공개가 아니어서 초안으로 내린 글이다.
	HiddenPosts []int64 `json:"hiddenPosts"`
	// MissingPosts는 Directus에서 사라졌지만 지우지 않고 남겨 둔 글이다.
	MissingPosts []int64 `json:"missingPosts"`
	// Kept는 Directus에서 사라졌지만 남겨 둔 글이 쓰고 있어 지우지 않은 분류다.
	Kept []string `json:"kept"`
	// SharedUsers는 달라졌지만 다른 블로그도 써서 고치지 않은 글쓴이다.
	SharedUsers []string `json:"sharedUsers"`
	UnusedTags  int      `json:"unusedTags"`
	// EmptyAlt는 대체 글이 없는 이미지가 있는 글이다.
	EmptyAlt []EmptyAlt `json:"emptyAlt"`
	// Leftovers는 마크다운 표기가 글자로 남은 글이다.
	Leftovers []Leftover `json:"leftovers"`
}

// SkippedPost는 가져오지 않은 글과 그 이유다.
type SkippedPost struct {
	Number     int64  `json:"number"`
	Status     string `json:"status"`
	Visibility string `json:"visibility"`
}

// EmptyAlt는 대체 글이 없는 이미지의 수다.
type EmptyAlt struct {
	Number int64 `json:"number"`
	Images int   `json:"images"`
}

// Leftover는 본문에 그대로 보이는 마크다운 표기다.
type Leftover struct {
	Number int64    `json:"number"`
	Syntax []string `json:"syntax"`
}

// describe는 원본을 보면 알 수 있는 것을 채운다.
func (r *Report) describe(c *content) {
	r.UnusedTags = len(c.unusedTags)
	// JSON에서 null 대신 빈 배열이 나가게 한다
	r.SkippedPosts, r.EmptyAlt, r.Leftovers = []SkippedPost{}, []EmptyAlt{}, []Leftover{}
	r.HiddenPosts = append([]int64{}, r.HiddenPosts...)
	r.MissingPosts = append([]int64{}, r.MissingPosts...)
	r.Kept = append([]string{}, r.Kept...)
	r.SharedUsers = append([]string{}, r.SharedUsers...)
	for _, p := range c.skipped {
		r.SkippedPosts = append(r.SkippedPosts, SkippedPost{Number: p.Number, Status: p.Status, Visibility: deref(p.Visibility)})
	}
	for _, p := range c.posts {
		// 본문의 글자에 있는 따옴표는 &#34;로 바뀌어 있어 속성만 센다
		if n := strings.Count(p.rendered.HTML, ` alt=""`); n > 0 {
			r.EmptyAlt = append(r.EmptyAlt, EmptyAlt{Number: p.Number, Images: n})
		}
		if syntax := leftovers(p.rendered.HTML); len(syntax) > 0 {
			r.Leftovers = append(r.Leftovers, Leftover{Number: p.Number, Syntax: syntax})
		}
	}
}

// WriteText는 사람이 읽는 표를 쓴다.
func (r Report) WriteText(out io.Writer) error {
	var b strings.Builder
	fmt.Fprintf(&b, "블로그 %s, 콘텐츠 버전 %d\n", r.Blog, r.ContentVersion)
	if r.Changed {
		b.WriteString("바뀐 것이 있습니다.\n\n")
	} else {
		b.WriteString("바뀐 것 없음.\n\n")
	}
	row := func(name string, cells ...any) {
		b.WriteString(name + strings.Repeat(" ", 12-displayWidth(name)))
		for _, cell := range cells {
			value := fmt.Sprint(cell)
			b.WriteString(strings.Repeat(" ", max(1, 8-displayWidth(value))) + value)
		}
		b.WriteByte('\n')
	}
	row("", "원본", "만듦", "고침", "그대로", "지움")
	for _, line := range []struct {
		name  string
		count Count
	}{
		{"글", r.Posts},
		{"카테고리", r.Categories},
		{"태그", r.Tags},
		{"시리즈", r.Series},
		{"내비게이션", r.Navigations},
		{"글쓴이", r.Users},
		{"이미지", r.Media},
	} {
		c := line.count
		row(line.name, c.Source, c.Created, c.Updated, c.Unchanged, c.Removed)
	}
	fmt.Fprintf(&b, "\n새로 올린 파일 %d개 (변형본 포함)\n", r.Uploaded)

	section := func(title string, lines []string) {
		if len(lines) > 0 {
			fmt.Fprintf(&b, "\n%s\n  %s\n", title, strings.Join(lines, "\n  "))
		}
	}
	section("가져오지 않은 글 (발행되지 않았거나 공개가 아님)", each(r.SkippedPosts, func(p SkippedPost) string {
		return fmt.Sprintf("%d번: %s, %s", p.Number, p.Status, cmp.Or(p.Visibility, "공개 범위 없음"))
	}))
	section("공개를 그만둬 초안으로 내린 글", each(r.HiddenPosts, postNumber))
	section("Directus에서 사라졌지만 지우지 않은 글", each(r.MissingPosts, postNumber))
	section("남겨 둔 글이 쓰고 있어 지우지 않은 분류", r.Kept)
	section("다른 블로그도 써서 고치지 않은 글쓴이", r.SharedUsers)
	section("대체 글이 없는 이미지", each(r.EmptyAlt, func(e EmptyAlt) string {
		return fmt.Sprintf("%d번: %d개", e.Number, e.Images)
	}))
	section("마크다운 표기가 글자로 남은 글", each(r.Leftovers, func(l Leftover) string {
		return fmt.Sprintf("%d번: %s", l.Number, strings.Join(l.Syntax, " "))
	}))
	if r.UnusedTags > 0 {
		fmt.Fprintf(&b, "\n글이 없어 가져오지 않은 태그 %d개\n", r.UnusedTags)
	}
	_, err := io.WriteString(out, b.String())
	return err
}

func each[T any](items []T, line func(T) string) []string {
	lines := make([]string, len(items))
	for i, item := range items {
		lines[i] = line(item)
	}
	return lines
}

func postNumber(n int64) string { return fmt.Sprintf("%d번", n) }

// displayWidth는 터미널에서 차지하는 칸 수다. 한글은 두 칸이다.
func displayWidth(s string) int {
	width := 0
	for _, r := range s {
		width++
		if unicode.Is(unicode.Hangul, r) {
			width++
		}
	}
	return width
}
