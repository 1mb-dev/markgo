package services

import (
	"html/template"
	"testing"

	"github.com/1mb-dev/markgo/internal/config"
)

type renderProbe struct{ Title string }

// Handlers pass pointers inside the data map, and a pointer prints as its
// address, so any cache keyed on the printed data serves the pre-edit page.
func TestRenderToString_ReflectsEditedData(t *testing.T) {
	svc, err := NewTemplateService("", &config.Config{})
	if err != nil {
		t.Fatal(err)
	}

	svc.templates = template.Must(template.New("p").Parse(`{{ .article.Title }}`))

	a := &renderProbe{Title: "before"}
	if out, err := svc.RenderToString("p", map[string]any{"article": a}); err != nil || out != "before" {
		t.Fatalf("first render=%q err=%v", out, err)
	}
	a.Title = "after"
	if out, err := svc.RenderToString("p", map[string]any{"article": a}); err != nil || out != "after" {
		t.Errorf("render after edit=%q err=%v, want %q", out, err, "after")
	}
}
