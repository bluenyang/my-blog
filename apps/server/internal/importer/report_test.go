package importer

import (
	"slices"
	"strings"
	"testing"
)

func TestLeftovers(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, html string
		want       []string
	}{
		{"없음", `<p>별표 * 하나와 <strong>강조</strong></p>`, nil},
		{"닫히지 않은 강조", `<p>**굵게</p><p>또 **</p>`, []string{"**"}},
		{"모르는 콜아웃과 묶음", "<p>[!I]\n::unknown</p>", []string{"[!I]", "::unknown"}},
		{"코드 안은 세지 않는다", `<p><code>**</code></p><pre><code><span class="o">**</span></code></pre>`, nil},
	}
	for _, tt := range tests {
		if got := leftovers(tt.html); !slices.Equal(got, tt.want) {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestWriteText(t *testing.T) {
	t.Parallel()
	report := Report{
		Blog: "sample", ContentVersion: 3, Posts: Count{Source: 2, Unchanged: 2},
		SkippedPosts: []SkippedPost{{Number: 3, Status: "published", Visibility: "protected"}},
	}
	var out strings.Builder
	if err := report.WriteText(&out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"바뀐 것 없음.", "글                 2       0       0       2       0\n", "3번: published, protected"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("text does not contain %q:\n%s", want, &out)
		}
	}
	if strings.Contains(out.String(), "사라졌지만") {
		t.Errorf("empty sections are shown:\n%s", &out)
	}
}
