package importer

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
	Kept       []string `json:"kept"`
	UnusedTags int      `json:"unusedTags"`
}

// SkippedPost는 가져오지 않은 글과 그 이유다.
type SkippedPost struct {
	Number     int64  `json:"number"`
	Status     string `json:"status"`
	Visibility string `json:"visibility"`
}

// describe는 원본을 보면 알 수 있는 것을 채운다.
func (r *Report) describe(c *content) {
	r.UnusedTags = c.unusedTags
	for _, p := range c.skipped {
		r.SkippedPosts = append(r.SkippedPosts, SkippedPost{Number: p.Number, Status: p.Status, Visibility: deref(p.Visibility)})
	}
}
