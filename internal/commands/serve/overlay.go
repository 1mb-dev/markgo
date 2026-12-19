// Package serve — overlay file system for static assets.
//
// overlayFS implements http.FileSystem with filesystem-first, embedded-fallback
// semantics. When STATIC_PATH is set and the directory exists, the server
// mounts statics through this overlay: requests check the local tree first,
// then fall back to the embedded FS. This lets forks ship source-controlled
// assets (e.g. per-article banners under static/img/banners/) without
// mirroring the entire embedded tree.
//
// Successful local hits log at debug level for operator verification. Non-
// ENOENT local errors (e.g. EACCES from a mid-run chmod) emit a warning
// before falling through to embedded so the regression is not silent.
package serve

import (
	"bytes"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type overlayFS struct {
	local    http.FileSystem
	embedded http.FileSystem
	logger   *slog.Logger
}

func newOverlayFS(local, embedded http.FileSystem, logger *slog.Logger) *overlayFS {
	return &overlayFS{local: assetFiles{local}, embedded: embedded, logger: logger}
}

// assetTypes are the file types /static serves, each with the Content-Type it
// is sent as: what the embedded tree ships (TestAssetTypes_CoverEmbeddedTree)
// plus the image and font formats an operator overlays. STATIC_PATH may hold,
// or reach through a symlink or mount, drafts, uploads or logs, so the
// operator tree serves no other type (assetFiles), and pinStaticType sets the
// type: Go's MIME table lacks the font types, and an untyped file is typed by
// its content, so an upload holding HTML would be served as a page.
var assetTypes = map[string]string{
	".css":   "text/css; charset=utf-8",
	".js":    "text/javascript; charset=utf-8",
	".txt":   "text/plain; charset=utf-8",
	".woff":  "font/woff",
	".woff2": "font/woff2",
	".ttf":   "font/ttf",
	".otf":   "font/otf",
	".png":   "image/png",
	".jpg":   "image/jpeg",
	".jpeg":  "image/jpeg",
	".gif":   "image/gif",
	".webp":  "image/webp",
	".avif":  "image/avif",
	".svg":   "image/svg+xml",
	".ico":   "image/vnd.microsoft.icon",
}

// pinStaticType sets the Content-Type of every /static response for an asset
// type before the file server runs, which then never sniffs one.
func pinStaticType() gin.HandlerFunc {
	return func(c *gin.Context) {
		if ct, ok := assetTypes[strings.ToLower(path.Ext(c.Request.URL.Path))]; ok {
			c.Header("Content-Type", ct)
		}
		c.Next()
	}
}

// assetFiles serves from the operator tree only asset files (assetTypes)
// on paths with no segment starting with ".": STATIC_PATH set to a project
// root would otherwise serve .env, .git, drafts and uploads. Hidden paths read
// as absent, so they fall through to the embedded tree.
type assetFiles struct{ http.FileSystem }

func (a assetFiles) Open(name string) (http.File, error) {
	clean := path.Clean("/" + name)
	for _, seg := range strings.Split(clean, "/") {
		if strings.HasPrefix(seg, ".") {
			return nil, fs.ErrNotExist
		}
	}
	if _, ok := assetTypes[strings.ToLower(path.Ext(clean))]; !ok {
		return nil, fs.ErrNotExist
	}
	return a.FileSystem.Open(name)
}

// Open returns the local file if present, otherwise the embedded file.
//
// localClaims mirrors this local-first decision (file present, or non-ENOENT
// error → operator owns the path); keep the two in sync if this policy changes.
func (o *overlayFS) Open(name string) (http.File, error) {
	f, err := o.local.Open(name)
	if err == nil {
		o.logger.Debug("static overlay hit", "path", name)
		return f, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		o.logger.Warn("static overlay local read failed, falling through to embedded",
			"path", name, "error", err)
	}
	return o.embedded.Open(name)
}

// localClaims reports whether the operator overlay owns name — i.e. whether Open
// would serve a local file (or fail with a non-ENOENT error) rather than fall
// through to the embedded asset. precompressedStatic uses this to decide, before
// serving, whether an embedded pre-compressed variant would shadow an operator
// override; on a claim it defers to Open's serving path instead.
//
// Kept in lockstep with Open's local-first policy: same o.local, same error
// classification (a non-ENOENT error counts as a claim so the operator's intent
// to override wins and Open emits the single warning). This method does NOT log
// — Open owns the one warning per failed read, so a claim followed by Open never
// double-logs.
func (o *overlayFS) localClaims(name string) bool {
	f, err := o.local.Open(name)
	if err == nil {
		_ = f.Close()
		return true
	}
	return !errors.Is(err, fs.ErrNotExist)
}

// serveSwJs serves sw.js with overlay precedence: an operator-supplied
// <STATIC_PATH>/sw.js (localFS) wins as raw bytes; otherwise the embedded
// copy with __MARKGO_CACHE_VERSION__ substituted at startup is served from
// the cached substitutedBody. localFS may be nil when STATIC_PATH is unset
// or missing.
//
// Operator-overlay sw.js bypasses the build-version auto-bump (the operator
// owns their cache version). This is intentional; documented in
// docs/configuration.md.
//
// Failure-mode mirror with overlayFS.Open: ENOENT is silent (operator chose
// not to override), but non-ENOENT errors and operator misconfig (e.g. a
// directory at the overlay path) emit slog.Warn before fall-through so the
// regression isn't silent. The IsDir guard also avoids the directory
// redirect loop that c.FileFromFS / http.FileServer would trigger via
// gin's RedirectTrailingSlash.
func serveSwJs(localFS http.FileSystem, substitutedBody []byte, modTime time.Time, logger *slog.Logger) func(c *gin.Context) {
	return func(c *gin.Context) {
		if localFS != nil {
			f, err := localFS.Open("sw.js")
			switch {
			case err == nil:
				defer f.Close()
				stat, sErr := f.Stat()
				switch {
				case sErr != nil:
					logger.Warn("sw.js overlay stat failed; falling back to embedded", "error", sErr)
				case stat.IsDir():
					logger.Warn("sw.js overlay path is a directory; falling back to embedded")
				default:
					http.ServeContent(c.Writer, c.Request, "sw.js", stat.ModTime(), f)
					return
				}
			case errors.Is(err, fs.ErrNotExist):
				// Operator chose not to override — silent fall-through.
			default:
				logger.Warn("sw.js overlay open failed; falling back to embedded", "error", err)
			}
		}
		http.ServeContent(c.Writer, c.Request, "sw.js", modTime, bytes.NewReader(substitutedBody))
	}
}
