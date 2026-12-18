package web

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

var stylesheetLink = regexp.MustCompile(`<link rel="stylesheet" href="([^"]+)">`)

// A BLOG_STYLE theme loads after every markgo sheet, so its rules win over
// component rules of equal specificity instead of losing to whichever page
// sheet happened to load later.
func TestBaseTemplate_ThemeLinksLast(t *testing.T) {
	b, err := fs.ReadFile(Assets, "templates/base.html")
	if err != nil {
		t.Fatal(err)
	}
	links := stylesheetLink.FindAllStringSubmatch(string(b), -1)
	if len(links) < 2 {
		t.Fatalf("found %d stylesheet links in base.html", len(links))
	}
	last := links[len(links)-1][1]
	if !strings.HasPrefix(last, "/static/css/themes/") {
		t.Errorf("last stylesheet is %q, want the BLOG_STYLE theme", last)
	}
}

var (
	reducedMotion = regexp.MustCompile(`@media\s*\(prefers-reduced-motion:\s*reduce\)\s*\{`)
	transformDecl = regexp.MustCompile(`transform\s*:[^;}]*`)
)

// The theme loads last, so a reduced-motion override it shares a selector with
// would lose to the theme's own rule. Durations are forced with !important in
// main.css; a transform override needs the same to keep holding.
func TestReducedMotion_TransformOverridesAreImportant(t *testing.T) {
	checked := 0
	err := fs.WalkDir(Assets, "static/css", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".css") || strings.Contains(path, "/themes/") {
			return err
		}
		b, err := fs.ReadFile(Assets, path)
		if err != nil {
			return err
		}
		css := string(b)
		for _, loc := range reducedMotion.FindAllStringIndex(css, -1) {
			block := mediaBlock(css, loc[1])
			for _, decl := range transformDecl.FindAllString(block, -1) {
				checked++
				if !strings.Contains(decl, "!important") {
					t.Errorf("%s: %q inside prefers-reduced-motion lacks !important", path, strings.TrimSpace(decl))
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked == 0 {
		t.Fatal("no reduced-motion transform found; the check proved nothing")
	}
}

// mediaBlock returns the body of the block whose opening brace ends at start.
func mediaBlock(css string, start int) string {
	depth := 1
	for i := start; i < len(css); i++ {
		switch css[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return css[start:i]
			}
		}
	}
	return css[start:]
}
