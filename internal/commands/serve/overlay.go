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
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/1mb-dev/markgo/internal/config"
)

type overlayFS struct {
	local    http.FileSystem
	embedded http.FileSystem
	logger   *slog.Logger
}

func newOverlayFS(local, embedded http.FileSystem, logger *slog.Logger) *overlayFS {
	return &overlayFS{local: noDotfiles{local}, embedded: embedded, logger: logger}
}

// noDotfiles hides every path with a segment starting with "." from the
// operator tree: STATIC_PATH set to a project root would otherwise serve .env
// and .git. Hidden paths read as absent, so they fall through to the embedded
// tree, which ships no dotfiles (web/embed_test.go).
type noDotfiles struct{ http.FileSystem }

func (d noDotfiles) Open(name string) (http.File, error) {
	for _, seg := range strings.Split(path.Clean("/"+name), "/") {
		if strings.HasPrefix(seg, ".") {
			return nil, fs.ErrNotExist
		}
	}
	return d.FileSystem.Open(name)
}

// checkOverlayScope refuses a STATIC_PATH that holds ARTICLES_PATH or
// UPLOAD_PATH: /static would serve drafts raw and uploads inline, typed by
// content. Directories compare by identity (os.SameFile) after symlinks
// resolve, so case-insensitive and symlinked paths match; a path not created
// yet (UPLOAD_PATH is made at startup) is checked through its nearest
// existing parent. A symlink inside STATIC_PATH pointing out is not detected.
func checkOverlayScope(cfg *config.Config) error {
	if !dirExists(cfg.StaticPath) {
		return nil
	}
	static, err := os.Stat(cfg.StaticPath)
	if err != nil {
		return nil
	}
	for _, p := range []struct{ key, path string }{
		{"ARTICLES_PATH", cfg.ArticlesPath},
		{"UPLOAD_PATH", cfg.Upload.Path},
	} {
		if p.path != "" && dirWithin(p.path, static) {
			return fmt.Errorf("STATIC_PATH %q contains %s %q, which /static would serve to anyone: point STATIC_PATH at a directory holding only the assets you override", cfg.StaticPath, p.key, p.path)
		}
	}
	return nil
}

// dirWithin reports whether dir is root or lies below it.
func dirWithin(dir string, root os.FileInfo) bool {
	cur, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	if resolved, evalErr := filepath.EvalSymlinks(cur); evalErr == nil {
		cur = resolved
	}
	for {
		if info, statErr := os.Stat(cur); statErr == nil && os.SameFile(info, root) {
			return true
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return false
		}
		cur = parent
	}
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
