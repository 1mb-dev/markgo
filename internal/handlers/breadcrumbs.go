package handlers

import (
	"github.com/1mb-dev/markgo/internal/models"
	"github.com/1mb-dev/markgo/internal/services"
	articlepkg "github.com/1mb-dev/markgo/internal/services/article"
)

// articleTrail is the one breadcrumb trail for an article page: the visible
// crumbs and the BreadcrumbList schema both derive from it, so they cannot
// disagree. URLs are site-relative; the last crumb carries the canonical path.
// Dedicated-route articles (pages, /about) live outside the writing graph.
func articleTrail(a *models.Article) []services.Breadcrumb {
	trail := []services.Breadcrumb{{Name: "Home", URL: "/"}}
	if !articlepkg.DedicatedRouteArticle(a) {
		trail = append(trail, services.Breadcrumb{Name: "Writing", URL: "/writing"})
	}
	return append(trail, services.Breadcrumb{Name: a.DisplayTitle(), URL: articlepkg.CanonicalURLFor(a)})
}

// visibleTrail drops the last crumb's URL: base.html renders a crumb without
// a URL as the current page, never as a link to itself.
func visibleTrail(trail []services.Breadcrumb) []services.Breadcrumb {
	out := append([]services.Breadcrumb(nil), trail...)
	if n := len(out); n > 0 {
		out[n-1].URL = ""
	}
	return out
}
