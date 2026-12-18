package serve

import (
	"encoding/json"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/1mb-dev/markgo/internal/config"
	"github.com/1mb-dev/markgo/internal/middleware"
)

const breadcrumbBlogTitle = "Crumb Blog"

// titleless posts: neither has a title, so a surface that reads the raw Title
// renders empty. want is what DisplayTitle derives from each one's text.
var titlelessPosts = []struct {
	file, slug, body, want string
}{
	{
		file: "ama.md",
		slug: "ama-crumb",
		body: "---\nslug: ama-crumb\ntype: ama\ndate: \"2026-12-01T10:00:00Z\"\nquestion: What do you use to write\n---\n\nVim, mostly.\n",
		want: "What do you use to write",
	},
	{
		file: "thought.md",
		slug: "thought-crumb",
		body: "---\nslug: thought-crumb\ndate: \"2026-12-02T10:00:00Z\"\n---\n\nTidy desks make quiet mornings\n",
		want: "Tidy desks make quiet mornings",
	},
}

func newBreadcrumbRouter(t *testing.T, seoEnabled string) *gin.Engine {
	t.Helper()
	articles := t.TempDir()
	for _, p := range titlelessPosts {
		if err := os.WriteFile(filepath.Join(articles, p.file), []byte(p.body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("ENVIRONMENT", "test")
	t.Setenv("GIN_MODE", "")
	t.Setenv("BASE_URL", "https://blog.example")
	t.Setenv("BLOG_TITLE", breadcrumbBlogTitle)
	t.Setenv("SEO_ENABLED", seoEnabled)
	t.Setenv("ADMIN_USERNAME", "")
	t.Setenv("ADMIN_PASSWORD", "")
	t.Setenv("CORS_ALLOWED_ORIGINS", "")
	t.Setenv("ARTICLES_PATH", articles)
	t.Setenv("UPLOAD_PATH", t.TempDir())
	t.Setenv("ORPHAN_SWEEP_DISABLED", "true")
	t.Setenv("STATIC_PATH", "")
	t.Setenv("TEMPLATES_PATH", "")

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	router, _, err := setupServer(cfg, discardLogger())
	if err != nil {
		t.Fatalf("setupServer: %v", err)
	}
	t.Cleanup(middleware.ShutdownRateLimiters)
	return router
}

var (
	currentCrumb  = regexp.MustCompile(`<li class="breadcrumb-item breadcrumb-current" aria-current="page">([^<]*)</li>`)
	linkedCrumbs  = regexp.MustCompile(`<li class="breadcrumb-item"><a href="([^"]*)">`)
	ogImageAlt    = regexp.MustCompile(`<meta property="og:image:alt" content="([^"]*)">`)
	twImageAlt    = regexp.MustCompile(`<meta name="twitter:image:alt" content="([^"]*)">`)
	itempropName  = regexp.MustCompile(`<meta itemprop="name" content="([^"]*)">`)
	jsonLDScripts = regexp.MustCompile(`<script type="application/ld\+json">(.*?)</script>`)
)

func breadcrumbListLast(t *testing.T, body string) (name, item string) {
	t.Helper()
	for _, m := range jsonLDScripts.FindAllStringSubmatch(body, -1) {
		var s struct {
			Type  string `json:"@type"`
			Items []struct {
				Name string `json:"name"`
				Item string `json:"item"`
			} `json:"itemListElement"`
		}
		if json.Unmarshal([]byte(m[1]), &s) != nil || s.Type != "BreadcrumbList" {
			continue
		}
		if len(s.Items) == 0 {
			t.Fatal("BreadcrumbList has no items")
		}
		last := s.Items[len(s.Items)-1]
		return last.Name, last.Item
	}
	t.Fatal("no BreadcrumbList JSON-LD on the page")
	return "", ""
}

func submatch(t *testing.T, re *regexp.Regexp, body, what string) string {
	t.Helper()
	m := re.FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("%s not found", what)
	}
	return html.UnescapeString(m[1])
}

// Every surface that names a titleless post agrees on DisplayTitle: the visible
// trail, the BreadcrumbList, the image alt and the fallback itemprop.
func TestBreadcrumbs_TitlelessPostsNameEverySurface(t *testing.T) {
	for _, seo := range []string{"true", "false"} {
		router := newBreadcrumbRouter(t, seo)
		for _, p := range titlelessPosts {
			w := serve(router, http.MethodGet, "/writing/"+p.slug, nil)
			if w.Code != http.StatusOK {
				t.Fatalf("SEO_ENABLED=%s %s: status %d", seo, p.slug, w.Code)
			}
			body := w.Body.String()

			if got := submatch(t, currentCrumb, body, "current crumb"); got != p.want {
				t.Errorf("SEO_ENABLED=%s %s: visible crumb %q, want %q", seo, p.slug, got, p.want)
			}
			for _, m := range linkedCrumbs.FindAllStringSubmatch(body, -1) {
				if m[1] == "/writing/"+p.slug {
					t.Errorf("SEO_ENABLED=%s %s: the current crumb is a link", seo, p.slug)
				}
			}
			if seo == "true" {
				name, item := breadcrumbListLast(t, body)
				if name != p.want {
					t.Errorf("%s: BreadcrumbList last name %q, want %q", p.slug, name, p.want)
				}
				if want := "https://blog.example/writing/" + p.slug; item != want {
					t.Errorf("%s: BreadcrumbList last item %q, want %q", p.slug, item, want)
				}
				continue
			}

			// With SEO off, base.html's static fallbacks name the post.
			wantAlt := p.want + " - " + breadcrumbBlogTitle
			if got := submatch(t, ogImageAlt, body, "og:image:alt"); got != wantAlt {
				t.Errorf("%s: og:image:alt %q, want %q", p.slug, got, wantAlt)
			}
			if got := submatch(t, twImageAlt, body, "twitter:image:alt"); got != wantAlt {
				t.Errorf("%s: twitter:image:alt %q, want %q", p.slug, got, wantAlt)
			}
			if got := submatch(t, itempropName, body, "itemprop name"); got != p.want {
				t.Errorf("%s: itemprop name %q, want %q", p.slug, got, p.want)
			}
		}
	}
}
