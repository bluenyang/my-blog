package importer

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/bluenyang/my-blog/apps/server/internal/directus"
	"github.com/bluenyang/my-blog/apps/server/internal/media"
	"github.com/bluenyang/my-blog/apps/server/internal/render"
)

const (
	// workers는 함께 옮기는 이미지 수다.
	workers = 4
	// maxFailures만큼 실패하면 Directus나 저장소가 멈춘 것으로 보고 남은 이미지를 시도하지 않는다.
	maxFailures = 10
	// avatarSize는 가장 크게 보이는 128px의 두 배다.
	avatarSize = 256
)

// preparer는 이미지를 올리고 본문을 렌더링한다. DB는 건드리지 않는다.
type preparer struct {
	source   *directus.Client
	library  *media.Library
	mediaURL string
	renderer *render.Renderer
	content  *content
	uploaded int
}

func (p *preparer) run(ctx context.Context) error {
	usedBy, problems := p.findImages()
	if err := problemsError(problems); err != nil {
		return err
	}
	if err := p.saveImages(ctx, usedBy); err != nil {
		return err
	}
	return problemsError(p.render())
}

// findImages는 옮길 이미지와 그것을 쓰는 곳을 찾는다.
// 렌더러가 이미지로 읽은 주소를 그대로 얻으려고 주소를 바꾸지 않고 한 번 렌더링해 본다.
func (p *preparer) findImages() (usedBy map[string][]string, problems []string) {
	usedBy = map[string][]string{}
	use := func(id, where string) {
		if id != "" && !slices.Contains(usedBy[id], where) {
			usedBy[id] = append(usedBy[id], where)
		}
	}
	for _, s := range p.content.series {
		use(deref(s.Thumbnail), "series "+s.Slug)
	}
	for _, n := range p.content.navigations {
		if p.source.Count(deref(n.URL)) > 0 {
			problems = append(problems, fmt.Sprintf("navigation %q: url points to directus", n.Label))
		}
	}
	for _, post := range p.content.posts {
		where := fmt.Sprintf("post %d", post.Number)
		use(deref(post.Thumbnail), where)
		markdown := deref(post.Content)
		result, err := p.renderer.Render(markdown, nil)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", where, err))
			continue
		}
		found := 0
		for _, src := range result.UnresolvedImages {
			id, _, ok := p.source.AssetID(src)
			if !ok {
				problems = append(problems, fmt.Sprintf("%s: image is not a directus file: %s", where, src))
				continue
			}
			found++
			use(id, where)
		}
		// HTML로 직접 쓴 이미지는 렌더러가 조용히 지우고, 파일 링크는 Directus를 내리면 끊어진다
		if total := p.source.Count(markdown); total > found {
			problems = append(problems, fmt.Sprintf("%s: %d of %d directus urls are not markdown images", where, total-found, total))
		}
	}
	return usedBy, problems
}

func (p *preparer) saveImages(ctx context.Context, usedBy map[string][]string) error {
	p.content.images = make(map[string]media.Image, len(usedBy))
	p.content.avatars = map[string]string{}
	var (
		mu       sync.Mutex
		wg       sync.WaitGroup
		problems []string
		slots    = make(chan struct{}, workers)
	)
	// start는 자리가 날 때까지 기다렸다 job을 시작한다. 너무 많이 실패했으면 시작하지 않는다.
	start := func(what string, job func() (uploaded int, done func(), err error)) {
		slots <- struct{}{}
		mu.Lock()
		stop := len(problems) >= maxFailures || ctx.Err() != nil
		mu.Unlock()
		if stop {
			<-slots
			return
		}
		wg.Go(func() {
			defer func() { <-slots }()
			uploaded, done, err := job()
			mu.Lock()
			defer mu.Unlock()
			p.uploaded += uploaded
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", what, err))
				return
			}
			done()
		})
	}
	for id, where := range usedBy {
		start(fmt.Sprintf("image %s (%s)", id, strings.Join(where, ", ")), func() (int, func(), error) {
			image, uploaded, err := p.library.Save(ctx, func(ctx context.Context, width int) ([]byte, error) {
				if width == 0 {
					return p.source.Asset(ctx, id, nil)
				}
				return p.source.Asset(ctx, id, &directus.Transform{Width: width})
			})
			return uploaded, func() { p.content.images[id] = image }, err
		})
	}
	for _, user := range p.content.users {
		if user.Avatar == nil {
			continue
		}
		start("avatar of "+nickname(user), func() (int, func(), error) {
			data, err := p.source.Asset(ctx, *user.Avatar, &directus.Transform{Width: avatarSize, Height: avatarSize})
			if err != nil {
				return 0, nil, err
			}
			key, uploaded, err := p.library.SaveOne(ctx, data)
			return uploaded, func() { p.content.avatars[user.ID] = key }, err
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return fmt.Errorf("copy images: %w", ctx.Err())
	}
	slices.Sort(problems)
	if len(problems) >= maxFailures {
		problems = append(problems, "too many images failed, the rest were not tried")
	}
	return problemsError(problems)
}

// render는 본문을 만들고 원문의 이미지 주소를 바꾼다. 이미지가 하나라도 빠진 글은 저장하지 않게 문제로 돌려준다.
func (p *preparer) render() (problems []string) {
	for _, post := range p.content.posts {
		result, err := p.renderer.Render(deref(post.Content), p.resolve)
		if err == nil && len(result.UnresolvedImages) > 0 {
			err = fmt.Errorf("unresolved images: %s", strings.Join(result.UnresolvedImages, ", "))
		}
		if err == nil && p.source.Count(result.HTML) > 0 {
			err = errors.New("directus urls are left in the html")
		}
		if err == nil {
			post.markdown, err = p.rewrite(deref(post.Content), result.HTML)
		}
		if err != nil {
			problems = append(problems, fmt.Sprintf("post %d: %v", post.Number, err))
			continue
		}
		post.rendered = result
	}
	return problems
}

// rewrite는 원문의 Directus 주소를 원본 파일의 공개 주소로 바꾼다. Directus를 내린 뒤에도 편집기가 이 원문을 쓴다.
// 글자로 찾아 바꾸므로, 바꾼 원문으로 만든 HTML이 html과 같은지 확인한다.
func (p *preparer) rewrite(markdown, html string) (string, error) {
	images := map[string]media.Image{}
	out := p.source.ReplaceAssets(markdown, func(id string) (string, bool) {
		image, ok := p.content.images[id]
		if !ok {
			return "", false
		}
		address := image.OriginalURL(p.mediaURL)
		images[address] = image
		return address, true
	})
	result, err := p.renderer.Render(out, func(src string) (render.Image, bool) {
		u, err := url.Parse(src)
		if err != nil {
			return render.Image{}, false
		}
		query := u.Query()
		u.RawQuery, u.Fragment = "", ""
		image, ok := images[u.String()]
		if !ok {
			return render.Image{}, false
		}
		return p.show(image, query), true
	})
	if err != nil {
		return "", err
	}
	if result.HTML != html || p.source.Count(out) > 0 {
		return "", errors.New("image urls in the markdown could not be replaced")
	}
	return out, nil
}

func (p *preparer) resolve(src string) (render.Image, bool) {
	id, query, ok := p.source.AssetID(src)
	if !ok {
		return render.Image{}, false
	}
	image, ok := p.content.images[id]
	if !ok {
		return render.Image{}, false
	}
	return p.show(image, query), true
}

// show는 본문에 넣을 주소와 크기를 정한다.
func (p *preparer) show(image media.Image, query url.Values) (out render.Image) {
	out.URL, out.Srcset = image.URLs(p.mediaURL)
	out.Width, out.Height = displaySize(image, query)
	return out
}

// displaySize는 작성자가 주소에 ?width=120처럼 적어 둔 크기를 지킨다. 지금 사이트에서는 그 크기로 보인다.
func displaySize(image media.Image, query url.Values) (width, height int) {
	scale := func(size, from, to int) int { return max(1, int(math.Round(float64(size)*float64(to)/float64(from)))) }
	if w, err := strconv.Atoi(query.Get("width")); err == nil && w > 0 && w <= 1<<14 {
		return w, scale(w, image.Width, image.Height)
	}
	if h, err := strconv.Atoi(query.Get("height")); err == nil && h > 0 && h <= 1<<14 {
		return scale(h, image.Height, image.Width), h
	}
	return image.Width, image.Height
}
