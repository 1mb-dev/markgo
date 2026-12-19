# Changelog

All notable changes to MarkGo will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [3.33.0] - 2026-12-19

### Upgrading from 3.32.1

- `STATIC_PATH` serves only `.css`, `.js`, `.txt`, `.woff`, `.woff2`, `.ttf`, `.otf`,
  `.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`, `.avif`, `.svg` and `.ico`, and nothing on a
  path with a segment starting with `.`. Any other file there (`.json`, `.html`, `.md`,
  `.xml`, `.pdf`, `.map`, `.webmanifest`, `.well-known/`) now returns 404; serve it
  another way. Every file of a listed type under `STATIC_PATH` is public.
- `TEMPLATES_PATH`: re-copy `base.html` and `compose.html`.
- The `BLOG_STYLE` theme now links after every page stylesheet, so its rules beat
  component rules of equal specificity: check a custom theme for rules that used to lose.
  Custom themes load from `<STATIC_PATH>/css/themes/<name>.css`; the docs said
  `css/<name>.css`.
- Compose refuses a title or description over 500 characters with a 400. An edit or
  publish keeps a longer value already in the file, as long as it does not grow.
- Rolling back to 3.32.1 needs no migration; 3.32.1 serves every file under
  `STATIC_PATH` again.

### Security

- `/static` serves no dotfiles and only asset types from `STATIC_PATH`. 3.32.1 served any
  file under it, so one pointed at a project root served `.env` and files under `.git/`.
- `/static` sends each asset type with a fixed Content-Type, never one sniffed from the
  file, so a file holding HTML reached through `STATIC_PATH` is not served as a page.
- A response outside the public routes that sets a cookie, `no-cache` in 3.32.1, is now
  `private, no-cache`, so a shared cache does not replay it to another visitor.

### Fixed

- Thoughts and AMAs are named by their display title in BreadcrumbList data,
  `og:image:alt`, `twitter:image:alt` and the `itemprop` name.
- The contact form's SMTP deadline stays inside `SERVER_WRITE_TIMEOUT` (two-thirds of it,
  at most 10 seconds), and startup warns when that shortens it.
- Non-ASCII display names and subjects in contact mail are RFC 2047 encoded, and long
  headers are folded under 998 octets.
- An `.ico` upload is inserted as an image, not a link.
- Compose cuts a slug derived from a long title to 100 characters; 3.32.1 failed with a
  500 when the slug made the post's filename too long for the filesystem. Stored slugs do
  not change.
- `docs/configuration.md` lists every key the config reads.

## [3.32.1] - 2026-12-18

### Upgrading from 3.32.0

- Delete `EMAIL_USE_SSL` from `.env`; nothing reads it.
- An unset `EMAIL_TO` now sends contact mail to `BLOG_AUTHOR_EMAIL`. 3.32.0 sent it to the
  placeholder `your.email@example.com`. With both unset the contact form is off.
- Email settings no longer stop startup. An incomplete or invalid setup turns the contact
  form off, and the about page falls back to its `BLOG_AUTHOR_EMAIL` mailto link; with
  `EMAIL_HOST`, `EMAIL_USERNAME` or `EMAIL_PASSWORD` set, startup logs a warning naming the
  field.
- `EMAIL_PORT=465` turns the contact form off; use 587. 3.32.0 showed the form, and every
  send failed after 10 seconds.
- Rolling back to 3.32.0: an invalid email setup with `EMAIL_USERNAME` or `EMAIL_PASSWORD`
  set stops 3.32.0 from starting, and an unset `EMAIL_TO` sends mail to
  `your.email@example.com`.

### Security

- `go.mod` requires Go 1.26.12. A source build on Go 1.26.10 or 1.26.11 linked
  GO-2026-7052, -7051, -7049, -7039, -7037 and -6859 from the standard library. Release
  binaries and the image build on Go 1.27 and were not affected.

### Removed

- `EMAIL_USE_SSL`. It was read but unused; mail upgrades to STARTTLS whenever the server
  offers it.

### Fixed

- `EMAIL_FROM` and `EMAIL_TO` with a display name (`Jane <jane@example.com>`) now deliver.
  The SMTP envelope carries the bare address; headers keep the display name.
- An IPv6 literal in `EMAIL_HOST`, bare or bracketed, connects.
- `markgo init --quick` no longer writes a port into `EMAIL_FROM`
  (`noreply@localhost:3000`), which failed validation once credentials were set.
- The pages list and the admin AMA column take their width from `--max-content-width`.

## [3.32.0] - 2026-12-12

### Upgrading from 3.31.2

- Delete `CORS_ALLOWED_METHODS` and `CORS_ALLOWED_HEADERS` from `.env`; nothing reads
  them. Each `CORS_ALLOWED_ORIGINS` entry is now checked at boot: `*`, `null`, wildcard
  hosts, paths, userinfo, queries, fragments, IPv6 zones, non-ASCII hosts and malformed
  ports stop startup with an error naming the entry.
- systemd: copy `deployments/etc/systemd/system/markgo.service` over the installed unit
  and run `systemctl daemon-reload`. Under the old unit `ProtectSystem=strict` leaves
  `articles/` and `uploads/` read-only. The unit creates `uploads/`; `articles/` and
  `logs/` must exist.
- docker compose: the container is now `markgo` (was `markgo-app`), and the nginx service,
  the `logs` volume and the network are gone. Run `docker compose up -d --remove-orphans`,
  or the old nginx container keeps ports 80 and 443. The file needs Compose 2.24 or newer.
- With `BASE_URL` set to https, cookies are `Secure` even in development, so a plain-http
  local run with that `BASE_URL` cannot log in or submit forms. Use an http `BASE_URL`
  locally.
- Rolling back to 3.31.x ignores `BIND_ADDRESS` and listens on all interfaces. Firewall
  the port first if you rely on it.

### Security

- Responses default to `Cache-Control: no-cache`. Static assets, uploads, `sw.js`,
  `favicon.ico`, `robots.txt`, `humans.txt` and `manifest.json` stay
  `public, max-age=3600` unless the response sets a cookie (`private, no-cache`) or is an
  error (`no-cache`). A shared cache kept public responses whole, `Set-Cookie` and
  error statuses included, and replayed them to every visitor.
- Cookies are `Secure` whenever `BASE_URL` is https. `ENVIRONMENT` defaults to
  development, so an https site that never set it sent cookies without `Secure`.
- Trailing-slash redirects ignore `X-Forwarded-Prefix` and an absolute-form request's
  scheme and host. Either could send the redirect to another site.
- The login redirect target rejects backslashes and control characters, which some
  browsers read as `//` and so as another host.
- `/debug` mounts only in development with admin credentials set, behind login. 3.31.2
  served it, pprof included, to anyone when no admin credentials were set, and
  `ENVIRONMENT` defaults to development.
- The `_csrf` cookie is set only on pages that render its token. 3.31.2 set it on every
  unauthenticated GET, static assets included, which a shared cache replays to every
  visitor.
- CORS no longer answers preflights, so a cross-origin JSON POST from another site fails;
  same-origin pages are unaffected. Development no longer allows localhost:3000 and :3001
  by default, which replaces the 3.31.2 note.
- The pre-commit hook scans staged content with gitleaks, using the staged
  `.gitleaksignore`, and refuses to commit without gitleaks installed. This replaces the
  3.31.2 hook note.
- The release workflow grants `contents: write` to the release job only.

### Added

- `BIND_ADDRESS` sets the listen interface: an IP literal, or unset for all interfaces.
  `--health-check` probes it and reads `.env` as `serve` does.

### Changed

- `docker compose` runs the production image on 8080, with `ENVIRONMENT`, `PORT` and
  `BIND_ADDRESS` fixed whatever `.env` says. Serve it behind TLS with an https
  `BASE_URL`. `docker-compose.override.yml`, `Dockerfile.dev` and the unused pre-commit
  framework config are deleted, which replaces the 3.31.2 `Dockerfile.dev` note.
- The contact form's SMTP exchange is bounded at 10 seconds and a failure answers 500.
  `net/smtp` sets no deadline, so a server that accepted and then stalled held the request
  open. Port 465 (implicit TLS) still does not work and now fails after 10 seconds;
  `EMAIL_USE_SSL` is read but unused.
- The contact form sends a resubmitted message again. 3.31.2 marked a message sent before
  trying, so a visitor whose send failed got an error on every retry for 5 minutes.
- A stale session cookie is no longer cleared on a 401. The clear was the one cookie
  written without `Secure`, and a stale token fails validation anyway.

### Fixed

- The contact form shows its success message. It checked for a `success` field the server
  never sent.
- An edited post renders its edit. The template render cache keyed on the printed page
  data, where a post is a pointer, so it served the page from before the edit.

## [3.31.2] - 2026-12-12

### Security

- The image builds on Go 1.27.5, fixing GO-2026-7052, -7051, -7049, -7039, -7038 and
  -7037 in the 1.27.4 standard library; govulncheck reports a call path from markgo for
  each. Release binaries build on the latest 1.27 patch at tag time.
- Bump `golang.org/x/net` from v0.60.0 to v0.65.0 (GO-2026-7052, -7051, -6866, -6860) and
  `golang.org/x/crypto` from v0.57.0 to v0.61.0 (GO-2026-5932).
- `CORS_ALLOWED_ORIGINS` defaults to none. Unset, it allowed `http://localhost:3000` and
  the placeholder `https://yourdomain.com`, a domain no operator controls; development
  still allows localhost:3000 and :3001, and neither `.env.example` nor `markgo init` sets
  it. A `.env` from an earlier version of either sets it: keep only origins that need
  access.

### Changed

- CI scans the binary in the Docker image with `govulncheck -mode=binary`. The Security
  job scans source on Go 1.26, so it cannot see advisories in the Go 1.27 standard library
  the image ships with.
- Dependabot raises indirect Go modules. `x/net` and `x/crypto` are indirect here, so
  version updates never raised them.
- Direct modules: `github.com/1mb-dev/goflow` 1.5.1 → 1.6.0,
  `github.com/1mb-dev/obcache-go/v2` 2.0.2 → 2.1.1, `github.com/andybalholm/brotli`
  1.2.6 → 1.3.0, `github.com/yuin/goldmark` 1.8.6 → 1.8.7, `golang.org/x/text`
  0.43.0 → 0.45.0.
- CI also runs on main daily and on manual dispatch. A Dependabot auto-merge is pushed by
  `GITHUB_TOKEN`, which starts no CI run, so main could sit on a commit CI had never seen.
- `Dockerfile.dev` installs air v1.67.4 and delve v1.27.2 instead of `@latest`, so a
  rebuild changes tools only when a commit does. Dependabot does not raise `go install`
  pins; they move by hand.

### Fixed

- `Vary: Origin` no longer depends on whether the request's origin is allowed, and CORS
  headers go only to configured origins. A precompressed CSS or JS asset replaced
  `Vary: Origin` with `Vary: Accept-Encoding`, so a shared cache could serve one origin's
  `Access-Control-Allow-Origin` to another. Every origin, allowed or not, also received
  the allow-methods, allow-headers, expose-headers and max-age headers.
- `POST /contact` and `POST /ama/submit` answer 415 to a body not labeled
  `application/json`. They parsed JSON whatever the label, and a `text/plain` POST is one
  a browser sends cross-origin without a preflight, so any page could submit questions and
  messages through its visitors, past the per-IP limit.
- `make lint` runs again. 3.31.1 dropped the golangci-lint pin it reads from `ci.yml`, and
  the pinned linter cannot load packages built by Go 1.27, so it now lints on the `go.mod`
  toolchain.
- The pre-commit secret check scans only the lines a commit adds. It grepped whole staged
  files, so a message-only amend, or any edit to a file already holding a secret-like line
  or a `${{ secrets.* }}` reference, reported secrets, and a staged file whose name held a
  space or a non-ASCII character was never scanned.

## [3.31.1] - 2026-10-24

### Security

- Bump `golang.org/x/net` from v0.55.0 to v0.60.0 (GO-2026-6617, -6612, -6611, -6610,
  -6603, all in `x/net/http2`). Not reachable: the package is linked only through gin's
  h2c support, which markgo never enables, and the server speaks plain HTTP/1.1. The
  module is indirect, so Dependabot version updates never raised it.
- Release binaries and the image build on the current Go 1.27 patch. They were pinned to
  1.26.5, whose `crypto/x509` (GO-2026-6809) is reachable through SMTP STARTTLS when email
  is configured.

## [3.31.0] - 2026-08-07

### Added

- `markgo --health-check` probes the running server's `/health` endpoint and exits 0
  when healthy, 1 otherwise. The runtime image is `FROM scratch` with no shell or curl,
  so the binary has to be able to check itself.
- CI builds the Docker image and waits for the container to report healthy. The Go jobs
  compile the binary, not the container, which is how a broken health check survived
  eleven months in a shipped artifact.
- `release.yml` accepts `workflow_dispatch` for a publish-free dry run, so an action or
  toolchain bump can be exercised before a tag is pushed rather than during one.

### Fixed

- Link cards show what distinguishes the link, not just its host. The display text was
  the hostname alone, so every link to a platform rendered identically — two posts
  pointing at different repositories both read `github.com`. The path is now kept, with
  whole trailing segments dropped until it fits the pill, so a long path shortens rather
  than truncating mid-word. Bare-domain links are unaffected. Applies to the feed card
  and the article detail page, which share the helper.
- The link pill can no longer wrap to a second line or widen the page. It was
  `width: fit-content` with no bound, so a long enough target grew past its card;
  it now caps at its container with a single-line ellipsis, verified down to a 60px
  container on both surfaces.
- An unset `TEMPLATES_PATH` no longer globs the working directory. `filepath.Join("",
  "*.html")` is `"*.html"`, so any unrelated `.html` file in the directory markgo happened
  to start in was parsed as the template set, and boot failed with a set missing every
  name it needed — a failure that appeared as a recipe breaking with no version or config
  change, as the directory accumulated files. Empty now means embedded without touching
  the filesystem.
- CLI errors print the wrapped cause. `Error: Failed to set up server` with the cause
  dropped gave no indication of which subsystem failed; errors now go to stderr with a
  `Cause:` line. This is the operator's own terminal, not an HTTP response body — the
  v3.30.1 error-disclosure hardening applies to the latter.
- `.env.example` no longer ships `STATIC_PATH=./web/static` and
  `TEMPLATES_PATH=./web/templates`. Both are documented as defaulting to empty, and the
  example contradicted that: `cp .env.example .env` (per `docs/configuration.md`) put every
  static asset behind the overlay, where shadowed files lose their pre-compressed variants
  and build-version ETag — `main.css` served 38,725 bytes instead of 6,385, with no
  validator to revalidate against.
- Container health check works. The `HEALTHCHECK` directive carried a trailing
  `|| exit 1`, which makes Docker parse it as `CMD-SHELL` — unrunnable on a `scratch`
  image with no `/bin/sh` — and the `--health-check` flag it invoked was never
  implemented. Every image published since v1.0.0 reported unhealthy, stalling any
  `depends_on: service_healthy` and orchestrator readiness gate.

### Changed

- `make lint` installs and runs the golangci-lint version pinned in `ci.yml` rather than
  whatever is on `PATH`, so local lint results match CI instead of reporting issues CI
  passes.
- Docker builds drop `-a`, `-installsuffix cgo`, and `-extldflags "-static"` — all
  no-ops under `CGO_ENABLED=0`, and `-a` forced a full standard-library rebuild every
  time — and gain `-trimpath`. Output architecture is an overridable `ARG TARGETARCH`
  defaulting to amd64, so buildx can target arm64 without changing what the current
  builder produces.

### Security

- **Unauthenticated read of `/admin/stats` and `/admin/metrics` is fixed.** `SoftSessionAuth`
  decided between the login overlay and a hard 401 by testing the request for
  `Accept: application/json`. A caller sending anything non-committal — `*/*`, or no
  Accept header at all, which is curl's default — matched neither branch and fell
  through to the handler, which returned its payload in full: Go version, goroutine
  count, heap and GC statistics, uptime, and article/draft/tag counts. Present since
  the endpoints moved under `/admin`; affects any deployment with `ADMIN_USERNAME` and
  `ADMIN_PASSWORD` set. No article content, credentials, or session data was reachable,
  and write paths were never exposed. Fixed twice over: soft-fail now requires an
  explicit `text/html` Accept, and the two JSON-only endpoints moved to hard
  `SessionAuth`, which has no fall-through path at all. Browser behaviour is unchanged.
- Go toolchain 1.26.4 → 1.26.5 for GO-2026-5856.
- `golang.org/x/crypto` 0.48.0 → 0.52.0, `golang.org/x/net` 0.51.0 → 0.55.0,
  `golang.org/x/sys` 0.41.0 → 0.45.0, `golang.org/x/text` 0.38.0 → 0.40.0.
- `github.com/yuin/goldmark` 1.8.2 → 1.8.5, `github.com/andybalholm/brotli` 1.2.1 → 1.2.2.

## [3.30.1] - 2026-07-03

### Fixed

- JSON error responses no longer expose server paths via `err.Error()` details.
  Errors are logged server-side; responses carry the user-facing message only.
- Compose preview now sanitizes markdown output through bluemonday UGC policy,
  matching the published-page rendering path.

## [3.30.0] - 2026-07-03

### Fixed

- All interactive elements on authed surfaces (compose, admin, drafts, AMA) and
  six missed public surfaces now use the `--tap-target` (44px) and
  `--tap-target-min` (24px) design tokens introduced in v3.27.0. Form inputs
  classified as primary interactive controls. Shared `.sheet-close` class
  extracted from duplicated compose/ama-sheet CSS.
- Compose submit/edit and AMA answer handlers gained `MaxBytesReader` limits.
  These were the only POST handlers missing body-size caps.

## [3.29.0] - 2026-06-27

### Added

- Footer nav is now two rows: content discovery (Home, Writing, Tags, Categories,
  Pages) above author/connection (About, Subscribe). Home link resolves #137.

## [3.28.0] - 2026-06-27

### Added

- Clean type routes — `/thought`, `/link`, `/article`, `/ama` as first-class
  paths. Filter pills and pagination emit these URLs instead of `/?type=X`.

## [3.27.0] - 2026-06-10

### Fixed

- The filter row on the home page no longer pushes the whole page sideways on
  narrow phones — it wraps instead of overflowing.

### Changed

- Touch targets across the app are now comfortably sized on mobile — buttons,
  filters, tag and appearance controls are easier to hit on a phone. Reading
  text and inline links are unchanged.

## [3.26.0] - 2026-06-10

### Added

- Reader text-size control. The theme popover now has a Small / Medium / Large
  switch that scales the article reading text (not the page chrome, and the line
  width stays fixed). Your choice is remembered and applied before the page
  paints, so there's no flash of the old size on reload. It layers on top of
  your browser's own zoom and font settings rather than replacing them.
- A "View post →" link on the success message after you publish, so you can jump
  straight to the live post.

### Fixed

- The offline indicator now appears when you open the app while already offline,
  not only when the connection drops mid-session.

## [3.25.1] - 2026-06-10

### Fixed

- Pre-compression is no longer lost across the whole site when you override a
  static asset. v3.25.0 disabled gzip/brotli for *every* embedded stylesheet and
  script the moment `STATIC_PATH` overlaid any single file (a logo, a colour) —
  so a bare-binary deployment that tweaks one asset silently went back to serving
  the full uncompressed `main.css`. Compression is now decided per file: an asset
  you override is served as-is, while everything you didn't override keeps its
  compressed variants and revalidation. Overriding a file live (without a
  restart) is still picked up on the next request.

### Changed

- Build hygiene: a stray local `.DS_Store` under `web/static` can no longer be
  baked into a development build (release builds were never affected).

## [3.25.0] - 2026-06-10

### Added

- The binary now serves its own pre-compressed CSS and JS. At startup it gzip-
  and brotli-compresses the embedded stylesheets and scripts once, then serves
  the best variant your browser accepts — so a first visit (or any cold cache)
  downloads far less: the main stylesheet drops from 35 KB to about 6 KB over
  brotli. This needs no compressing reverse proxy in front, so a bare-binary
  deployment gets the same transfer savings a proxied one would. Each encoding
  carries its own validator, so revalidation stays correct across the compressed
  and uncompressed forms. Deployments that override static assets via
  `STATIC_PATH` are unchanged (those files are served as-is), and HTML
  compression remains the proxy's job.

## [3.24.1] - 2026-06-09

### Fixed

- Font preload ignored a swapped body font. The high-priority preload added in
  v3.23.0 was hardcoded to Inter, so a deployment that overlays `css/fonts.css`
  via `STATIC_PATH` to use a different face preloaded Inter (unused) on every
  page while the real font went unpreloaded. The preload is now driven by a new
  `FONT_PRELOAD_URL` setting (defaults to Inter; set empty to disable), and the
  server warns at startup if the URL doesn't resolve in your static assets.

## [3.24.0] - 2026-06-09

### Fixed

- Stale pages after a deploy. A blanket `Cache-Control: public, max-age=3600`
  applied to every response, so a returning visitor could see an hour-old page
  (a new or edited post invisible until the cache expired) and an hour-old
  stylesheet after an upgrade. HTML now revalidates — `no-cache` plus a weak
  ETag — so new content appears immediately and an unchanged repeat load costs a
  small `304` instead of re-sending the page. CSS and JS carry a build-version
  ETag and revalidate too, so a release is picked up on the next request rather
  than waiting out the cache. Fonts and images keep the one-hour cache (they
  don't change on a deploy).

## [3.23.0] - 2026-06-09

### Added

- Previous/next navigation in the article footer — finishing a post now links
  straight to the neighbouring writing (newer/older) instead of dead-ending at
  the back button. Especially helps reading flow on mobile.

### Changed

- Syntax highlighting (highlight.js, ~122 KB) is loaded on demand now, only on
  pages that actually contain code blocks. Text posts — thoughts, links, the
  feed — no longer download or parse it, cutting their first-paint cost.
- The body font (Inter) is preloaded, so it fetches at priority instead of
  waiting for the stylesheet to parse — faster first text paint on mobile.

## [3.22.5] - 2026-06-08

### Fixed

- Rate-limit keying no longer collapses behind a same-host reverse proxy when
  `TRUSTED_PROXIES` is unset. Loopback (`127.0.0.0/8`, `::1`) is now auto-trusted
  in that case, so a proxy on the same host (e.g. Caddy → 127.0.0.1) keys the
  limiter on the real client with no configuration — previously every visitor
  collapsed onto the loopback peer, turning the per-client limits global (login
  5/15min became a single bucket, allowing operator lockout from `/admin`). A
  loopback peer is unspoofable from the network, so a forged `X-Forwarded-For`
  from a public client is still ignored. Off-host proxies are unchanged: set
  `TRUSTED_PROXIES` to the proxy CIDR(s); the runtime proxy-trust warning remains
  their backstop. (#119)
- Data race in the proxy-trust detector's one-shot warning — the collapse count
  is now snapshotted under the lock instead of re-read from the shared map.

### Changed

- The startup "Rate limiting configuration" log now reports the client-IP keying
  posture (`trusted_proxies` and `trusted_proxies_source`), surfacing the
  proxy-trust mode at boot instead of only when the runtime detector trips.

## [3.22.4] - 2026-06-08

### Changed

- Tags and categories are normalized at load — lowercased, trimmed, and
  de-duplicated — so a term written in mixed casing across articles (e.g. "Go"
  in one post, "go" in another) no longer splits into two tag pages, tag-cloud
  entries, and sitemap URLs. Note: tags now display in lowercase.
- RSS, JSON Feed, and sitemap responses send `Cache-Control: public,
  max-age=3600`, sparing the server from regenerating them on every crawler hit.

## [3.22.3] - 2026-06-08

### Fixed

- Schema.org `dateModified` and `og:article:modified_time` now come from the
  frontmatter date instead of the file mtime — mtime is reset by image builds and
  checkouts, churning the dates on every deploy and getting the freshness signal
  discounted. Completes the v3.22.2 sitemap change for the page-level metadata.
- Date-less pages no longer emit `0001-01-01T00:00:00Z` in their structured data
  (`datePublished`/`dateModified`) or Open Graph (`article:published_time`,
  `article:modified_time`) — the date fields are omitted when absent.

## [3.22.2] - 2026-06-08

### Fixed

- Sitemap `<lastmod>` no longer emits the bogus zero-time `0001-01-01T00:00:00Z`
  for date-less pages — search engines rejected it as an invalid date. `lastmod`
  now comes from the frontmatter date (deploy-stable) and is omitted when absent;
  static index entries omit it too, rather than reporting a synthetic "now" on
  every request.
- Tag and category pages whose slug contains `+` (e.g. `c++`) now resolve — the
  route parameter was being URL-decoded twice, turning `+` into a space.

### Added

- The sitemap now includes tag and category pages (`/tags/<tag>`,
  `/categories/<category>`) that list at least two articles, each with a
  `lastmod` of its most recent article. Single-article terms are omitted to avoid
  thin pages; they remain reachable via the articles that link to them.

## [3.22.1] - 2026-06-08

Follow-ups from the v3.22.0 review: sharper, more honest feedback at the input and
rate-limiting boundaries. No configuration changes.

### Changed

- The proxy-trust advisory now detects the actual failure — many forwarded client
  IPs collapsing onto a single ClientIP — instead of inferring from the peer
  address. It now also catches a reverse proxy on a public IP (e.g. a cloud load
  balancer) with `TRUSTED_PROXIES` unset, which the previous heuristic missed.

### Fixed

- The rate limiter logs once when its client-tracking ceiling is reached, instead
  of silently rejecting every new client IP with no signal.
- A quick-publish request with an invalid or reserved page slug now returns 400
  with the reason, instead of a misleading 500.
- Quick-publish oversized-body detection now uses the same codec-agnostic check as
  the other endpoints, closing a latent path where a large body could be
  misreported as a 400.
- The contact form validates field minimum lengths inline (matching the AMA form
  and the server's rules), so a too-short name/subject/message shows a field-level
  message instead of a generic failure.

## [3.22.0] - 2026-06-08

Hardens the public input surface: everything an unauthenticated request can
reach is now bounded in size, rate-limited on the real client IP, and validated
where it enters the system. **Operators behind a reverse proxy must set
`TRUSTED_PROXIES`** for rate limiting to key on the real client rather than the
proxy's IP.

### Added

- **`TRUSTED_PROXIES`** — comma-separated reverse-proxy CIDRs/IPs. Set this
  behind a proxy so `X-Forwarded-For` is honored only from trusted hops; bare
  IPs are accepted and a malformed entry fails startup. Unset keeps the
  direct-bind posture (keys on the connecting IP). List every proxy in the
  chain; for Cloudflare→Caddy, trust the full chain or the limiter collapses to
  the CDN edge.
- **`RATE_LIMIT_LOGIN`** — dedicated login throttle (default 5 / 15 min),
  configurable so a mistyped password doesn't hard-lock the operator.

### Changed

- Rate limiting now keys on the real client IP. gin trusts all proxies by
  default, which left the limiter both spoofable via `X-Forwarded-For` and prone
  to collapsing every visitor onto one proxy IP; proxy trust is now explicit
  (see `TRUSTED_PROXIES`). Direct-bind deployments are unaffected.

### Security

- **Login is rate-limited** (previously bounded only by the global limiter), and
  the login POST body is size-capped.
- **Contact and AMA submissions are size-capped** (64KB → 413) and contact
  fields are length-validated (name, subject, message → 400), instead of parsing
  unbounded input from unauthenticated callers.
- **Page slugs are validated when the post is created**, not only in the form
  handler — closing a gap where the quick-publish API could create a page with a
  reserved or malformed slug.
- **`/health` no longer exposes version or environment** to unauthenticated
  callers; the version remains on the authenticated `/admin/metrics`.

## [3.21.1] - 2026-06-08

Security. Fixes improper handling of user-supplied input in contact-form email
headers. Operators whose contact form is backed by SMTP should update.

### Fixed

- **Contact-form email header injection.** A user-supplied contact field could
  carry control characters into the outbound email's header block. Header values
  are now rejected at the single point where the message is built, so a forged
  header can never be emitted (and the email is not sent).

## [3.21.0] - 2026-06-08

A title yields the same slug whether an article is created from the CLI or the
web compose form. Slug generation and strict validation now have one home.

### Added

- `markgo new --slug <slug>` sets an explicit URL slug instead of deriving one
  from the title.

### Changed

- **CLI slug generation now matches the runtime.** `markgo new` derived slugs
  through a separate routine that stripped stop-words and capped length at five
  words, so the same title produced a different URL depending on creation path.
  It now uses the same `slug.Generate` the compose form uses. A title that
  derives an empty slug (e.g. non-Latin) fails with a `--slug` pointer instead
  of silently becoming `untitled`.
- The two strict slug validators (CLI `new` and the compose new-page form) are
  unified into one `slug.Validate`, and the three copies of the slug
  character-class regex collapse to one in `internal/slug`. As a result the CLI
  now also rejects reserved names (`feed`, `rss`, …) and the compose form now
  also rejects consecutive hyphens. The permissive guard for already-stored
  slugs is unchanged.
- New CLI articles now persist their slug in frontmatter (`slug:`), the same as
  the compose path, so the served URL honors `--slug` and stays stable if the
  title is later edited (previously the URL was always re-derived from the
  title at load).

## [3.20.1] - 2026-06-05

Internal hygiene. Slug generation and path-containment now live in one
`internal/slug` package; the backwards `article → compose` import edge is gone.
No user-facing change.

### Changed

- `generateSlug` (was duplicated verbatim in the article repository and the
  compose service) and `ContainSlugPath` consolidated into `internal/slug`.
- `release.yml` Go pin 1.26.0 → 1.26.4 (aligns with go.mod toolchain + ci.yml).

## [3.20.0] - 2026-06-03

Each feed card represents its content type as what it is. The AMA card no
longer dumps the whole answer into the feed.

### Changed

- **AMA cards show the question, not the answer.** An AMA card now renders the
  reader's question with a "Read the answer →" cue; the detail page reveals the
  answer. The question is stored in frontmatter (`question:`) and the answer in
  the body, so the answer can never leak into the card's data path. Existing
  answered AMAs (question + `---` + answer in the body) are normalized at load
  with no migration. The AMA detail page shows the question as its header and
  the answer as the body, and the question is indexed for search.
- **Thought cards drop the "→" arrow.** It implied more content behind the
  click, but thoughts are shown whole; the timestamp remains as an honest share
  permalink. Only AMA cards carry the arrow, where the click genuinely reveals
  the answer.

### Fixed

- Titleless posts (AMA, thought) had a blank `<title>`, `og:title`,
  `twitter:title`, and schema headline. These now derive from the post's
  display title — an AMA's question, a thought's opening line.

## [3.19.0] - 2026-06-03

Consistent card→detail navigation across every feed card type. Fixes #105.

### Fixed

- **Title-less feed cards no longer steal clicks from the cards above
  them (#105).** Whole-card click on thought/AMA cards was a stretched
  link — `.feed-card-permalink::after { position:absolute; inset:0 }` —
  that assumed its own card supplied a positioned containing block.
  `.feed-card-thought` set `position:relative`; `.feed-card-ama` did
  not, so the AMA card's overlay escaped to the initial containing
  block and blanketed every card above it — clicks across that whole
  region routed to the AMA post. `router.js` was never involved.

### Changed

- **Unified card navigation: one visible permalink per card, no
  whole-card overlay.** The stretched-link overlay is removed entirely
  (eliminating the bug class, not containing it). Titled cards (article,
  link) navigate via their title as before; title-less cards (thought,
  AMA) navigate via a visible, focusable timestamp permalink with an
  arrow cue and an `sr-only` accessible name. Card body text is now
  selectable on every card, and inline links inside thought/AMA content
  are clickable (the overlay previously swallowed them). Card meta is
  consolidated into one shared `card-meta` partial, and a new
  `permalink` template func routes every card href through
  `CanonicalURLFor` instead of a hardcoded `/writing/<slug>`.

## [3.18.2] - 2026-06-03

Security: Go toolchain bump.

### Security

- **Bump Go to 1.26.4** for standard-library fixes flagged by
  govulncheck: GO-2026-5039 (`net/textproto` includes unescaped input
  in errors — reachable from upload MIME parsing, SMTP, and error
  formatting) and GO-2026-5037 (`crypto/x509`). go.mod `toolchain`, the
  CI Go version, and the Docker build image now pin 1.26.4.

## [3.18.1] - 2026-05-19

Wave-5 operator feedback patch. Four issues from log.1mb.dev.

### Fixed

- **CSRF cookie now stable across GETs (#101).** The middleware rotated
  `_csrf` on every GET, even when a valid cookie was already present.
  SPA navigation only swaps `<main>`, so the meta token rendered in
  `<head>` went stale relative to the rotated cookie and subsequent
  XHRs (banner upload, etc.) 403'd. The middleware now reuses the
  existing cookie when its value decodes as 32 raw bytes of hex;
  rotation only on absence or malformed value.
- **Banner uploads no longer orphan on swap or remove (#103).**
  `HandleEdit` unlinks the previous banner file when it matches
  `/uploads/<slug>/<filename>` shape and the operator swaps or clears
  the field. External URLs, `/static/...` paths, and bare frontmatter
  filenames are operator-managed and left alone. ENOENT silent; other
  os.Remove failures warn-logged.
- **Autosave warning element contract pinned (#102).** The reported
  "Draft saving unavailable" at edit-mode load is not reproducible
  from the codebase: the template renders the warning element with
  `hidden`, and `compose.js` only flips it visible after a
  `localStorage.setItem` failure. Regression test added at the
  template layer.

### Added

- **Startup orphan-upload sweep (#103).** One pass per boot walks
  `<UPLOAD_PATH>/<slug>/` and removes files no article references —
  via banner field or body content (markdown image, raw HTML img/src,
  or plain link). URL-decoded, traversal-rejected. Async post-bind,
  60s timeout bound. Disable with `ORPHAN_SWEEP_DISABLED=true` if
  the operator manages files in the uploads tree independently of
  article references.
- **`data-count` on `.tag-cloud-item` (#100).** Lets forkers size or
  weight tags via CSS attribute selectors without JS.

## [3.18.0] - 2026-05-19

Compose readability pass + "Save Draft" regression fix.

### Fixed

- **Save Draft button published instead of drafting (#98).** `compose.js`
  disabled the submitter button before constructing `FormData(form,
  submitter)`. Per the HTML spec, disabled fields are skipped during
  entry-list construction — including the submitter — so `draft=on`
  never reached the wire. Reorder: build `body` before disabling
  buttons. Pre-existing in v3.17.0; surfaced during the readability pass.
- **Draft post-save redirected to a 404.** Server redirected to
  `canonicalPathForSlug(slug)` regardless of draft state; public routes
  exclude drafts, so the operator landed on `/writing/<slug>` 404 after
  a successful Save Draft. Now redirects to `/admin/drafts` when
  `input.Draft` is true. Same fix applied to `HandleEdit` for the
  edit-to-draft path.

### Changed

- `compose.js` `init()` decomposed into 6 inner-function helpers (preview,
  autosave, submit, image upload, banner upload, drag-drop). Shared
  utilities hoisted to outer scope; section-local helpers scoped to their
  section. AbortController signal closure preserved.

### Removed

- Dead `data-mode` attribute on `.compose-form` — set by template, read
  by no JS or CSS.

## [3.17.0] - 2026-05-18

Theme: **dark-mode contrast verification + SW cache auto-bump.** A WCAG
AA sweep across 5 color presets × 2 modes (light/dark) found 4 link-color
contexts failing the 4.5:1 ratio; all lifted to passing. Service-worker
cache version is now auto-injected from the build version at startup —
operators no longer need to remember to bump it on each release.

### Added

- **WCAG AA verification across all theme contexts.** `--color-primary`
  lifted in 4 contexts: ocean light (3.68 → 5.36), forest light
  (3.77 → 5.48), sunset light (3.56 → 5.18), default dark (3.45 → 7.02).
  The default-dark fix lives in `themes/minimal.css` — the lift was
  declared in main.css's dark block but `var(--theme-primary, #60a5fa)`
  never triggered because minimal.css set `--theme-primary` on `:root`
  unconditionally.
- **Auto-injected SW `CACHE_VERSION`.** Embedded `sw.js` ships a
  placeholder substituted at server startup from the running build
  version (`strings.TrimPrefix(constants.AppVersion, "v")`, `"dev"`
  fallback for unstamped builds). Operator-supplied
  `<STATIC_PATH>/sw.js` serves raw — operator owns their cache version
  and bypasses the auto-bump. Documented in `docs/configuration.md`.

### Removed

- **`web/static/css/articles.css`** — 5-line header-comment-only file;
  layout came from `components.css` all along.
- **`msapplication-navbutton-color`** meta tag — IE/Edge legacy, MDN
  deprecated, no modern browser honors it.

### Changed

- **`prependCard` in `compose-sheet.js`** now constructs DOM via
  `createElement` + `textContent` instead of `innerHTML` string
  concatenation. Behavior unchanged; the prior code escaped via a
  helper. Hygiene swap for grep-ability, not a security fix.

## [3.16.0] - 2026-05-18

Theme: **security headers + demo retire.** First user-driven scoping pass —
no anchoring issue. Closes two broken windows: the Pages demo had been
serving 96-day-stale wrong-account content, and the Security middleware
was shipping deprecated `X-XSS-Protection` while missing CSP / HSTS /
Permissions-Policy. A consolidated frontend audit doc catalogs deferred
items for v3.17.0+ cycles.

### Added

- **Content-Security-Policy** (enforcing) with a hardcoded SHA-256 hash
  for the single inline FOUC-prevention script in `base.html`.
  Directives: `default-src 'self'; base-uri 'self'; connect-src 'self';
  font-src 'self'; form-action 'self'; frame-ancestors 'none'; img-src
  'self' data: https:; object-src 'none'; script-src 'self' 'sha256-...';
  style-src 'self'`. JSON-LD blocks are unaffected (non-JS MIME).
- **Strict-Transport-Security**: `max-age=31536000; includeSubDomains`.
  The `preload` directive is intentionally omitted; opt-in deferred to a
  later cycle after observed stability.
- **Permissions-Policy**: denies camera, microphone, geolocation, payment,
  USB, magnetometer, gyroscope, accelerometer, and FLoC (`interest-cohort`).
- **`CSP_DISABLE` env var** (default `false`): set to `true` when an edge
  proxy emits its own CSP and you want to avoid double-headers. Other
  security headers always ship.
- **Regression tests** lock the FOUC script hash to `base.html` contents
  and assert exactly one inline JavaScript across templates — a future
  inline `<script>` addition without a hash entry fails CI before
  reaching users' browsers.
- **`Live install` README section** points at https://log.1mb.dev with
  honest-expectation framing ("may briefly lag during binary-pull cycles").
- **`docs/audit-2026-05-frontend.md`** indexes 11 deferred frontend
  findings (innerHTML at compose-sheet, compose accretion, modulepreload,
  Cmd-K, `<meta>` proliferation, etc.) — each filed as a GitHub issue with
  the `audit-finding` label for v3.17.0+ scoping.

### Removed

- **`X-XSS-Protection` header.** Deprecated by Chrome (removed in v78),
  never supported by Firefox, ignored by Safari. The `1; mode=block` value
  is meaningless on modern browsers and can introduce vulnerabilities on
  legacy ones. No migration impact.

### Operator actions (manual, post-merge)

- Disable the unused GitHub Pages deploy via repo settings or
  `gh api repos/1mb-dev/markgo/pages --method DELETE` — the current
  Pages serve is months-stale content from a pre-migration repo state.
- Update the repo `homepage` field to `https://log.1mb.dev` so the
  sidebar link survives the Pages disable.
- File 11 audit-finding issues from `docs/audit-2026-05-frontend.md` and
  backfill the `Issue` column with the resulting issue numbers.

## [3.15.1] - 2026-05-18

### Fixed

- `BLOG_AUTHOR_EMAIL` default dropped (was `your.email@example.com`). Empty
  value now hides the email card on `/about` and the `email` field in
  `/about` + article JSON-LD. Operators with the old placeholder in their
  `.env` should clear it. (#80)

## [3.15.0] - 2026-05-18

Theme: **page authoring + reach copy.** Wave-4 of log.1mb.dev feedback
closes the v3.13.0 / v3.14.0 deferred threads. Pages become authorable
through the compose UI rather than markdown-drop only (#79), and the
`/about` reach section's section heading + email card copy join the
existing operator-voiced AMA card via three new `ABOUT_REACH_*` env
vars (#78). A new exported `article.ValidateSlug` contract keeps
operator-supplied slugs consistent with the codebase-wide URL gate.

### Added

- **`/compose/new-page` authoring affordance (closes #79).** Separate
  GET route renders the compose form in page mode via `data-mode="page"`:
  required slug input, hidden `type=page`, banner/tags/categories/link_url
  hidden. Header "New page →" link surfaces the route from default
  `/compose`. Edit of an existing `type:page` article surfaces the same
  mode (header copy + hidden fields) while keeping the slug immutable.
  Page-mode `CreatePost` branches on `TypePage`: explicit operator-supplied
  slug, no `date:` frontmatter, no tags/categories. FAB quick-capture
  stays thought-scoped — pages need a slug and considered authoring;
  the full `/compose` surface is correct.
- **`article.ValidateSlug` — exported strict slug contract.** Used by
  the compose handler before write. Charset
  `^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`, 100-char cap, reserved set
  `{index, feed, rss, atom}`. Mirrors the codebase-wide `validSlug`
  gate at compose handlers so a slug accepted at create-time is also
  accepted at edit/publish-draft time. Path-traversal guard preserved.
  `FileSystemRepository.validateSlug` stays permissive for
  already-stored slugs at admin surfaces — two distinct contracts.
- **Three env vars for `/about` reach section copy (closes #78).**
  `ABOUT_REACH_HEADING` (section `<h2>`), `ABOUT_EMAIL_HEADING` (email
  card `<h3>`), `ABOUT_EMAIL_INTRO` (email card descriptive text).
  Defaults match the pre-v3.15.0 hardcoded literals byte-for-byte so
  `/about` renders identically without operator override. Pattern
  parity with the v3.14.0 `about_ama_*` wiring.

### Changed

- **Compose form Cancel link routes through `.canonicalPath`.**
  Previously hardcoded `/writing/{{ .slug }}`, which on `type:page`
  edits triggered the v3.13.0 301 to `/p/<slug>`. Now the handler
  threads `canonicalPathForSlug` into a `canonicalPath` data field
  consumed by the template, closing one more straggler in the
  `CanonicalURLFor` sweep.
- **Title required server-side for `type:page` submissions.** The
  template hint previously said "(required for pages)" without
  enforcement — empty-title page submissions silently created the
  file and redirected to `/`, stranding the operator. Now
  `validatePageInput` rejects empty title with a 400 + error banner;
  the template gains a `required` HTML attribute on title for
  page mode.

### Fixed

- **Compose hidden `type` field plumbed through `HandleSubmit` +
  `HandleEdit`.** Setup for the new `/compose/new-page` POST path;
  harmless for existing `/compose` flows because `UpdateArticle`'s
  generic-map frontmatter round-trip already preserved unknown keys
  (locked by `TestUpdateArticle_PreservesAMAFields` and a new
  `TestHandleEdit_PageRoundTrip` regression).

### Notes

- The originally-planned Phase 1 (claimed "edit-loses-type" bug fix)
  was dropped at execution after verifying the premise was wrong:
  `UpdateArticle` already preserves unknown frontmatter via generic-map
  round-trip; no regression existed to fix. Plumbing absorbed into the
  page-affordance commit. Fifth consecutive full-ritual release
  reinforces the value of test-first contract-locking before
  implementing claimed bug fixes.
- #80 (`BLOG_AUTHOR_EMAIL` placeholder default — surfaced during
  `/pb-think`) is deferred to its own change as a config-default
  behavior shift with separate review scope.

## [3.14.0] - 2026-05-18

Theme: **dedicated-route polish.** v3.13.0 made dedicated-route content
(`/about`, `/p/:slug`) structurally separate via the predicate but left
the experience incomplete: pages were invisible to sitemap and had no
reader-facing index, and `/about`'s adjacent AMA + mailto sections spoke
in default English even when the operator had configured `/ama` in their
own voice. v3.14.0 closes both — pages become operationally first-class
(sitemap + `/p` index + footer link), `/about` joins the sitemap, and
its reach section consolidates AMA + mailto into one card voiced by the
existing v3.11.0 `AMA_PAGE_*` env vars (closes #75).

### Added

- **`/p` index lists all published pages alphabetically by title.** New
  reader-facing route with footer link (between `/categories` and
  `/about`). Compact list rendering with optional description excerpts.
  Empty-state copy when no pages exist. Surfaces in `sitemap.xml` itself
  alongside the per-page entries.
- **Sitemap now includes pages, `/about`, and `/p`.** Each `type: page`
  article emits at `/p/<slug>` (priority 0.5, changefreq yearly); the
  `/p` index and `/about` add as static entries. Closes a latent gap:
  pages and /about were both silently absent from v3.13.0's sitemap
  because the upstream `GetPublished` excludes them via the predicate.
- **`/about` reach section (#75).** AMA promo and mailto-only contact
  consolidate into a single `about-reach` card with two affordance
  columns. AMA copy now reads from the existing v3.11.0
  `AMA_PAGE_HEADING` / `AMA_PAGE_INTRO` / `AMA_SUBMIT_LABEL` env vars,
  so `/ama` overlay and `/about` reach speak in the same operator voice.
  Surfaced from log.1mb.dev M3-polish-2 wave-2 feedback.

### Changed

- **All hardcoded `/writing/<slug>` URL emissions now route through
  `articlepkg.CanonicalURLFor`.** v3.13.0 caught five such sites in
  templates and `seo_helper`; this release sweeps the remaining 15 in
  `feed.go` (RSS Link/GUID, JSON Feed id/url, sitemap loc), `compose.go`
  (redirects + JSON response URLs), `taxonomy_handler.go` (collectionSchema),
  `post_handler.go` (canonical path + BlogPosting URL), and one
  `seo_helper.go` site. Compose redirects now do an article lookup so
  edited `type: page` articles land at `/p/<slug>` directly rather than
  via the v3.13.0 301.
- **RSS, JSON Feed, and Sitemap uniformly honor the dedicated-route
  predicate.** Previously each had its own `!a.Draft`-only filter
  upstream of the predicate; the canonical-URL switch surfaced and
  closes that drift class.
- README "four content types" corrected to five; `docs/design.md`
  pages discoverability sentence and "Three Streams" heading updated;
  `docs/configuration.md` Pages section's stale future-enhancement
  bullets dropped and Sitemap behavior corrected.

### Removed

- **Dead `seo.Helper.GenerateSitemap` method** (and orphan `URLSet` /
  `URL` types). `feed.Service.GenerateSitemap` is the live implementation
  served at `/sitemap.xml`; the `seo` package's sitemap was unreachable
  in production. `SEOServiceInterface` narrowed accordingly.

### Internal (for forkers)

- `Repository` and `ArticleServiceInterface` gain
  `GetPages() []*models.Article`. Forks implementing either interface
  (custom repositories or test mocks) need to add a stub. The shipped
  `FileSystemRepository`, `CachedRepository`, and `CompositeService`
  cover the default install.

## [3.13.0] - 2026-05-17

Theme: **one predicate for dedicated-route articles.** Markgo's `/about`
article quietly duplicate-rendered at `/writing/about`, in feeds, sitemap,
and taxonomy indexes — same content, two URLs, different chrome. The new
`page` content type would have shipped with exactly the same shape. v3.13.0
introduces a single `DedicatedRouteArticle` predicate at the article-service
layer that excludes both — fixing the latent /about duplicate AND enabling
`type: page` as the second case.

### Added

- **New `page` content type (#69).** Articles with `type: page` in
  frontmatter render at `/p/<slug>` instead of `/writing/<slug>`. Pages
  are evergreen non-feed content: "Run your own", `/now`, `/credits`.
  Excluded from /writing, RSS, JSON Feed, tag and category indexes; still
  indexed for search; date and "Updated" line hidden in render; back-link
  points to / rather than /writing. The `type: page` field must be
  explicit — unlike the other four types, page is never inferred. Schema.org
  emits `@type: WebPage` for pages (vs `Article` otherwise). See
  `docs/configuration.md#pages-v3130` for the full authoring contract.

### Fixed

- **`/about` no longer duplicate-renders at `/writing/about`** and in
  taxonomy/feeds. The /about handler has always owned `articles/about.md`,
  but every list-shaped endpoint also surfaced it under /writing. New
  `DedicatedRouteArticle(a)` predicate applied in `GetPublished`,
  `GetByTag`, `GetByCategory`, `GetFeatured`, `GetRecent` excludes both
  about-slugged and `type: page` articles from listings. Direct slug lookup
  and admin draft listing remain unfiltered so /about, /p/:slug, and the
  admin drafts page keep working.

### Changed

- `/writing/<dedicated-slug>` now 301-redirects to the canonical URL
  (`/writing/about` → `/about`; `/writing/<page-slug>` → `/p/<page-slug>`)
  for both GET and HEAD. Preserves inbound link equity for legacy URLs.
- SEO helper's URL builder consolidated as `buildCanonicalURL(article)`
  using the shared `article.CanonicalURLFor` helper, so OG tags, canonical
  links, and Schema.org `@id`/`url` all route through one place.

### Deferred

- Sitemap pages section (priority 0.5) — pages aren't currently emitted in
  sitemap.xml. Discovered via canonical URL after linking or via search.
  Lands when a `GetPages()` service method is added.
- Auto-populated nav slot for pages, `/p` index listing, `nav_priority`
  frontmatter, compose form "new page" affordance — v3.14.0+.

## [3.12.0] - 2026-05-17

Theme: **completing the brand-customization story.** v3.10.2's STATIC_PATH overlay
made favicons, fonts, themes, and OG images operator-overridable. The header
brand-logo was the lone holdout — template-embedded inline SVG, unreachable
from disk. v3.12.0 closes that gap with the same overlay mechanism, no new
config knob.

### Added

- **Custom brand-logo override (#70).** Drop your SVG at
  `<STATIC_PATH>/img/brand-logo.svg` to swap the header logo. Validated as
  well-formed XML with `<svg>` root and capped at 32 KiB; `class="brand-logo"`
  injected when absent; silent fallback when the file is missing; warned-and-
  fallback on validation failure. Surfaced by log.1mb.dev M3-polish-2 wave-3
  feedback — the reference deployment customizes favicons, OG default, fonts,
  and theme but until now had to ship markgo's default ellipse-J in the header.
  See `docs/configuration.md#branding` for the override contract and the full
  list of overlay-eligible brand assets.

### Changed

- `TemplateService` reads the brand-logo SVG from `web/static/img/brand-logo.svg`
  (embedded) at startup via a per-instance FuncMap helper, replacing the
  hardcoded inline SVG in `base.html`. Refuses to boot if the embedded default
  cannot be read (build invariant).

### Removed

- Unreferenced `web/static/img/logo.svg` artifact.

## [3.11.0] - 2026-05-17

First forward-looking release after the v3.10.x cleanup cycle. Theme:
**operator agency over user-visible interaction surfaces** — the compose
form gains a banner control, AMA submission copy becomes env-var
configurable, and one operator config knob over server restart behavior
lands alongside an adjacent cleanup-ordering bugfix it would otherwise
amplify.

### Added

- **Compose form banner control (F21).** The v3.10.0 `banner` /
  `banner_alt` frontmatter fields are now editable from the compose UI.
  Upload-based banners (saved to `uploads/<slug>/`) get a full file-input
  + preview + remove flow. Banners using absolute URLs (`https://...`) or
  server-absolute paths (`/static/...`) are preserved on edit but displayed
  read-only — operators swap those by editing the markdown directly. The
  upload itself reuses the existing `/compose/upload/:slug` endpoint.
- **AMA submission copy is operator-configurable (#63).** Five new env
  vars (`AMA_PAGE_HEADING`, `AMA_PAGE_INTRO`, `AMA_FORM_PLACEHOLDER`,
  `AMA_SUBMIT_LABEL`, `AMA_THANKYOU_COPY`) override the AMA overlay's
  copy. Defaults preserve current English verbatim. The overlay now
  renders an intro paragraph between the heading and the form.
  Plaintext-only; multi-line values collapse to a single block under HTML
  whitespace rules. Operators wanting paragraph breaks override the
  template via `TEMPLATES_PATH`. See `docs/configuration.md`.
- **`SHUTDOWN_TIMEOUT` env var.** Previously a hardcoded 30s in
  `serve/command.go`; now configurable for Caddy rolling-restart tuning.
  Duration-typed, via the existing `getEnvDuration` helper.

### Fixed

- **Graceful shutdown skipped cleanup on `server.Shutdown` error.** When
  the HTTP server's `Shutdown(ctx)` errored (most commonly a
  context-deadline-exceeded), the old code path called `HandleCLIError`
  which `os.Exit(1)`'d before `templateService.Shutdown()`,
  `sessionStore.Shutdown()`, and `middleware.ShutdownRateLimiters()`
  could run — undoing F15's v3.10.3 cleanup wiring. Lower
  `SHUTDOWN_TIMEOUT` values would have made the skip path hit more
  often. Cleanups now run regardless of `Shutdown`'s outcome; the
  exit-with-error happens after.
- **Orphan `banner_alt` in frontmatter.** Filling alt text without
  uploading a banner — or removing a banner while alt text was set —
  used to write `banner_alt: <text>` to frontmatter with no corresponding
  `banner` key. Server-side: `CreatePost` now only writes `banner_alt`
  when `banner` is non-empty; `UpdateArticle` drops both keys when
  `banner` is empty. Client-side: the Remove button also clears the alt
  input so the UI matches the server rule.
- **Banner field template type errors.** The new compose banner block
  initially used markgo's strict-typed `or(bool, bool)` and `not(bool)`
  template funcs with a three-arg `or` and a string argument — both
  errored at render time and truncated the response before
  `</body></html>` and the `<script src="/static/js/app.js">` tag,
  silently disabling all compose-page JS. Nested the `or` calls and
  replaced `not $banner` with `eq $banner ""`. Caught by Playwright
  acceptance, not unit tests.

### Internal

- Extracted `gracefulShutdown(ctx, shutdown, cleanups, logger) error` in
  `internal/commands/serve` so the cleanup-on-error invariant is
  regression-tested directly.
- Extracted `setIfNonEmpty(map, key, val)` in `internal/services/compose`
  so frontmatter assembly stays uniform and below the gocyclo threshold
  as new conditional fields land.

---

## [3.10.3] - 2026-05-17

Periodic-cleanup patch closing 11 findings from the v3.7.0→v3.10.2
comprehensive review plus a configuration relax (#64). The admin drafts
endpoint no longer leaks askers' email addresses, `/health` reports real
degradation instead of always-200, banner images render correctly across
SEO modes and Schema.org metadata, graceful shutdown drains session and
rate-limiter cleanup goroutines on SIGTERM, and `BLOG_STYLE` accepts any
non-empty value so the v3.10.2 STATIC_PATH overlay can deliver custom
themes as designed.

### Security

- `/admin/drafts` JSON branch now serialises `ToListView` (matching
  `/admin/writing`), so `AskerEmail` no longer reaches authenticated admin
  clients. PII was previously embedded in the raw `*models.Article`
  payload despite never being rendered in the HTML view.

### Fixed

- `BLOG_STYLE` validation accepts any non-empty value. The hardcoded
  `["minimal"]` allowlist contradicted both the `.env.example` docs and
  the v3.10.2 STATIC_PATH overlay (which exists for custom themes).
  Closes #64.
- Open Graph `article:tag` emits one `<meta>` per tag — the prior loop
  overwrote a single map key, leaving only the last tag in output.
- `writeFileAtomically` defers backup removal so rename-failure and
  temp-write-failure paths no longer strand `.backup` files next to
  articles.
- Banner images now resolve across every rendering path: `og:image` and
  `twitter:image` in `base.html`'s non-SEO branch, and Schema.org JSON-LD
  `image` in `article.html`. These previously hardcoded the static default
  regardless of `banner:` frontmatter.
- Search query string capped at 200 chars at handler entry, bounding the
  obcache key growth from probing bots.
- `migrateLegacyDB` sets the IndexedDB migration flag only on confirmed
  `deleteDatabase` `onsuccess`. The prior code set it on `onblocked` too,
  permanently stranding queued drafts when another tab held the legacy
  DB open during migration.
- `docs/GETTING-STARTED.md` no longer teaches the silently-broken
  "create `web/templates/`" auto-discovery workflow; rewritten to point
  at `TEMPLATES_PATH` and describe STATIC_PATH overlay semantics.
- README content-type count corrected from "three" to "four" (AMA
  shipped in v3.7.0). Added a `markgo new --type ama` example.

### Changed

- `/health` now checks `articleService.IsHealthy()` and returns 503 +
  `"status": "unhealthy"` on degradation. Previously always returned 200
  regardless of service state, silently misleading uptime monitors.
- Graceful shutdown drains `SessionStore` and rate-limiter cleanup
  goroutines on SIGTERM. The cleanup loops previously outlived the
  server socket close, racing rolling restarts (Caddy, systemd).

---

## [3.10.2] - 2026-05-17

Patch release: `STATIC_PATH` now overlays the embedded FS per file rather than
replacing it wholesale, finally delivering the filesystem-first fallback the
v3.1.0 CHANGELOG promised. Forks shipping source-controlled assets (e.g.
per-article banners from #54) no longer need to mirror the full `web/static/`
tree just to ship one PNG (#59). Bundled with a directory-listing fix on the
embedded-only static mount, and a follow-on fix for the `/sw.js` handler so
a misconfigured directory at `<STATIC_PATH>/sw.js` returns 404 instead of
looping.

### Fixed

- `STATIC_PATH` now overlays the embedded FS per file instead of replacing it
  wholesale. Forks shipping source-controlled assets (e.g. per-article banners
  from #54 at `<STATIC_PATH>/img/banners/<slug>.png`) no longer need to mirror
  the full `web/static/` tree to avoid 404s on un-mirrored paths. Aligns
  implementation with the filesystem-first fallback semantic stated in
  v3.1.0's CHANGELOG. Closes #59.
- Embedded-only static mount no longer exposes directory listings on paths
  like `/static/css/`. Local-mode already suppressed listings via gin's
  default wrapper; the embedded-only branch did not. Both branches now mount
  through `gin.OnlyFilesFS` for symmetric behavior.
- `/sw.js` handler explicitly rejects directory entries before serving,
  preventing a redirect loop when an operator misconfigures
  `<STATIC_PATH>/sw.js` as a directory rather than a file.

---

## [3.10.1] - 2026-05-17

Patch release with two bundled improvements. Banner addressing gains a
third form: server-absolute paths (`/static/img/...`) for source-controlled
editorial assets shipped alongside the deploy harness (#54). Color preset
picker becomes responsive — hovering or focusing a swatch live-previews
the change on the whole page, and dark-mode contrast is finally
AA-comfortable on all four presets, not just berry (#56).

### Added

- Server-absolute banner paths: `banner` now accepts values starting with `/`
  (e.g. `/static/img/banners/foo.png`) served by the static handler, in
  addition to absolute URLs and slug-relative upload paths. Lets editorial
  banners ship as source-controlled assets under `web/static/` without
  coupling frontmatter to `BASE_URL`. Closes #54.
- Color preset picker now live-previews on hover/focus: the document updates
  as you hover each swatch and reverts when the cursor or keyboard focus
  leaves the popover. Click still persists. Closes part of #56.

### Changed

- Dark-mode contrast lift extended to `ocean`, `forest`, and `sunset` color
  presets (previously only `berry` had a lift). Primary text/links now clear
  WCAG AA comfortably on the dark slate surface in all four presets. Closes
  part of #56.

### Fixed

- Color preset visibility in auto-dark mode: in v3.8, the dark-mode base rule
  `:root:not([data-theme="light"])` (specificity 0,1,1) silently overrode the
  preset rule `[data-color-theme=...]` (0,1,0), so `ocean`/`forest`/`sunset`
  users on system-dark saw default blue-400 regardless of their preset. The
  new per-preset selectors at specificity (0,2,1) restore preset visibility.
  `berry` was unaffected (had its own (0,2,1) override since v3.8).
- Color picker keyboard focus could strand a preview color on the document
  when Tab-out of the popover happened from a non-swatch element after a
  swatch had been previewed. Restore now triggers on any focus exit from
  the popover.

---

## [3.10.0] - 2026-05-16

Per-article banner image: optional `banner` + `banner_alt` frontmatter fields
render a hero image above the title on essays and drive social-share previews
(#51). Image sources flow through the same containment invariant as compose
uploads, so banners travel alongside other slug-scoped assets without a new
storage location to learn.

### Added

- **Banner image on essays** (#51) — set `banner: hero.jpg` in frontmatter to
  render a header image above the article title. Banner accepts a relative
  path (resolved against `uploads/<slug>/`) or an absolute `http(s)://` URL.
  `banner_alt` provides alt text; if omitted, the article title is used.
  Banner is the top-precedence source for `og:image` and Twitter card image;
  it also populates the `image` field on JSON Feed entries.
- **3-tier OG image precedence** — banner (declarative override) → first
  inline image in content (graceful fallback for pre-banner articles) →
  static default. Every article now emits exactly one `og:image` regardless
  of content shape.
- **`compose.ContainSlugPath` helper** — shared path-traversal containment
  for slug-scoped asset paths. Extracted from the upload handler so banner
  load-time validation enforces the same invariant.

### Notes

- **Essay-only by design.** Banner renders only on `type: article`. Setting
  it on thoughts, links, or AMA posts logs a warning and is otherwise
  ignored — each non-essay type has its own visual shape.
- **Validation.** Disallowed URL schemes (`javascript:`, `data:`, `file://`)
  and path-traversal attempts reject the article at load time. Missing files
  for relative paths log a warning and render anyway (browser broken-image
  is the visible failure signal).
- **Known limitation:** uploads associated with a deleted article (banner,
  inline images) are not cleaned up automatically. This is a pre-existing
  condition that predates the banner feature; a hygiene PR will address it
  separately.

---

## [3.9.0] - 2026-05-16

Engine-name personalization: install banner, email subjects, and test email body now carry the configured `Blog.Title` rather than the hardcoded `markgo` (#48). Client-side storage (localStorage + IndexedDB) namespaced per install so same-origin path-mounted MarkGo instances no longer collide on compose drafts, install state, or offline post queues. v3.8 data auto-migrates on first load.

### Changed

- **Engine name personalized in user-facing surfaces** (#48) — install banner,
  contact-form email subject, admin test-email subject, and test email body
  now use `Blog.Title` instead of the hardcoded `markgo`. Owners on
  multi-instance setups see their blog identity, not the engine name.
- **Client storage namespaced per blog** — `localStorage` keys and the
  `IndexedDB` database name move from the flat `markgo:` prefix to
  `markgo:${urlSlug}:` (slug derived server-side from `BaseURL`). Same-origin
  path-mounted MarkGo instances no longer collide. Existing v3.8 data is
  auto-migrated on first load; the legacy `markgo` IndexedDB is drained
  into the new database, then deleted. Migration is idempotent and
  fail-closed. **Breaking change for downgrades** — once migration runs,
  rolling back to v3.8 finds an empty legacy `markgo` IndexedDB; any offline
  posts that were drained are not readable by v3.8 and would be lost.
- **Note:** browsers with `localStorage` disabled (Safari private mode,
  quota exhausted) skip the migration. Existing v3.8 data remains under
  legacy keys but is unreadable by v3.9 — these browsers start with empty
  drafts and a fresh install-banner state.

---

## [3.8.0] - 2026-05-16

**Upgrade priority: HIGH** — closes an authentication bypass that allowed
unauthenticated `Accept: application/json` requests to read admin data
(drafts, article list, memory/goroutine stats, pending AMA submissions).
Self-hosted operators on <= v3.7.0 should upgrade immediately. Also lifts
HEAD probes to first-class, fixes AMA filename mislabeling, and brings
dark mode link contrast to WCAG AA.

### Security

- **Admin JSON auth bypass fixed** (#42) — `Accept: application/json` requests
  to `SoftSessionAuth`-mounted routes (`/admin/*`, `/compose/*`) previously
  bypassed the HTML login overlay and returned data without authentication.
  Fix is at the middleware layer; all current and future routes under this
  middleware are now protected by default. The HTML soft-fail path (login
  overlay) is preserved for browser callers.
- **`/metrics` moved behind admin auth** — secondary bypass discovered during
  fix review. Memory, goroutine, uptime, and environment JSON was reachable
  on the bare router with no authentication. Now mounted under the admin
  group at `/admin/metrics`. **Breaking change for `/metrics` consumers** —
  scrapers must now authenticate via admin session cookie.

### Added

- **HEAD method support on all public + admin routes** (#43) — uptime probes
  (UptimeRobot, Pingdom, Better Stack) and conditional requests now return
  proper status codes instead of 404. Implemented via global
  `DiscardBodyOnHEAD` middleware that wraps the response writer for HEAD,
  plus a `registerGET` helper that registers each public/admin GET on both
  methods. Debug and pprof groups deliberately skipped (admin tooling, not
  monitor targets).
- **SECURITY.md** — disclosure policy with threat model, reporting channels,
  supported-versions table, and 90-day coordinated disclosure window.

### Fixed

- **AMA submission filenames** (#44) — files were written as
  `<date>-thought-<id>.md` regardless of content type. New `slugPrefixFor`
  helper derives the prefix from `input.Type` so AMA submissions land as
  `<date>-ama-<id>.md`. Empty type still maps to `thought` (preserves
  historical default); truly unknown types fall back to neutral `post`.
- **Dark mode link contrast** — default and Berry presets failed WCAG AA
  (3.3:1) against the dark surface. Dark mode now overrides
  `--color-primary` to lighter shades (default 7.0:1, Berry 6.8:1);
  Ocean, Forest, and Sunset already passed and are untouched.

### Tests

- **SoftSessionAuth JSON-bypass regression net** — 19 cases at the
  middleware level (Accept-header variants, auth state combinations) and
  10 cases wiring real middleware + admin handlers (no leaky keys
  assertions). Earlier admin tests exercised handlers without middleware
  and would not have caught the bypass.
- **Authenticated AMA happy-path E2E** — public submit, unauthenticated
  moderation rejected, authenticated moderation persists answer to disk.

### Changed

- **Lint**: 14 pre-existing staticcheck findings cleared (`WriteString(fmt.Sprintf(...))`
  → `fmt.Fprintf(...)`); two gosec warnings annotated with reasoning (log
  injection false positive on structured slog; G703 already covered by
  sibling G304 nosec).
- **CI**: `golangci-lint` pinned from v2.9.0 to v2.11.4 to match local;
  future bumps via dependabot.
- **Branch protection**: `main` now requires 4 CI checks (Lint, Test,
  Security, Build) — enables dependabot auto-merge.

### Deferred to v3.9

Items intentionally left for the next cycle (rationale in
`todos/releases/v3.8.0/`):

- JavaScript test framework decision (architecture pending)
- Tests for `compose.js` and `router.js` (depends on framework choice)
- HTML fallback for unauthenticated XHR responses (low-value progressive
  enhancement)
- Robust handling of malformed URLs in link-type submissions

---

## [3.7.0] - 2026-02-15

AMA (Ask Me Anything) — a fourth content type. Readers submit questions via FAB or bottom nav, author moderates and answers from admin, published Q&As flow into the home feed.

### Added

- **AMA content type**: `type: ama` articles with `asker` and `asker_email` frontmatter fields, draft=pending / published=answered workflow
- **AMA submission sheet**: bottom sheet (mobile) / centered modal (desktop) with name, email (optional), question fields, client-side math captcha, honeypot spam prevention, character counter
- **Admin AMA page** (`/admin/ama`): pending question cards with answer textarea, publish and delete actions, live count updates
- **AMA feed card**: distinct card design with "Q" badge, asker attribution, answer excerpt — appears in home feed with dedicated filter pill
- **FAB dual-purpose**: compose button (auth) / AMA question mark button (unauth), keyboard shortcut Cmd/Ctrl+.
- **Bottom nav AMA button**: prominent raised-circle center button for unauthenticated users, dispatches `fab:ama`
- **About page CTA**: "Ask Me Anything" section with trigger button
- **Focus trap utility** (`focus-trap.js`): shared Tab/Shift+Tab trap for modal dialogs, used by both compose-sheet and ama-sheet
- **AMA handler tests**: submission, honeypot, validation, answer publish, delete, edge cases
- **Compose service AMA support**: `LoadArticle` round-trips Asker/AskerEmail/Type fields, `DeletePost` for admin removal

### Fixed

- **Bottom nav login swap**: `swapBottomNavToCompose()` targeted removed `.bottom-nav-subscribe` class — updated to `.bottom-nav-ama`
- **Keyboard shortcut conflict**: changed from Cmd+N (browser "new window") to Cmd+. for compose/AMA trigger
- **Focus trap missing**: compose-sheet and ama-sheet dialogs declared `role="dialog"` without trapping keyboard focus (WCAG violation)

---

## [3.6.0] - 2026-02-14

Structural reliability release. No new features. Every change closes a security gap, eliminates an inconsistency class, or removes duplication.

### Added

- **`auth-fetch.js` module**: single source of truth for mutation fetches — CSRF injection, auth error detection, and structured JSON responses
- **Upload rate limiting**: per-endpoint rate limit (20 req/5min production), environment-aware defaults, configurable via `RATE_LIMIT_UPLOAD_*` env vars
- **`abortWithError` middleware helper**: content-negotiated error responses (JSON for API clients, styled HTML for browsers) on all middleware error paths

### Changed

- **Middleware error responses**: all `AbortWithStatus()` calls in session, CSRF, and rate limit middleware replaced with `abortWithError()` — no more empty response bodies
- **CSRF enforcement**: admin route group now has CSRF middleware applied at group level (was per-route opt-in on drafts only)
- **JS fetch consolidation**: compose, compose-sheet, drafts, offline-queue, admin, and contact modules refactored to use `authenticatedFetch`/`authenticatedJSON` — removed 6 duplicate `getCSRFToken` implementations and manual CSRF header injection
- **CSS design token**: extracted `--max-content-width` from 14 hardcoded `42rem` values
- **CollectionPage JSON-LD**: consolidated from inline template logic to handler pattern (tags, categories, archive)
- **Service worker**: cache version bumped to v4 to force invalidation after JS changes

### Fixed

- **`relativeTime` and `timeAgo`**: guard against zero time values (previously displayed "Jan 1, 0001")
- **admin.js CSRF gap**: admin actions (cache clear, etc.) were sending POST requests without CSRF tokens — now injected via `authenticatedJSON`
- **Config leak in JSON error responses**: `renderHTML` no longer serializes full template data (including admin credentials) when returning JSON — extracts only safe fields
- **Template crash on canonical line**: `html/template` `and` function with mixed types (string + bool) halted execution on every page — replaced with nested `{{ if }}` blocks
- **Duplicate SEO meta tags**: per-page `-head` templates now gated by `{{ if not .config.SEO.Enabled }}` to prevent duplicate description/OG/Twitter tags across all public pages (9 templates fixed)
- **About page missing OG description**: handler now sets `description` in template data for proper `og:description` and `twitter:description` generation

---

## [3.5.0] - 2026-02-14

Org migration, Go 1.26, and build improvements.

### Changed

- **Module path**: migrated from `github.com/vnykmshr/markgo` to `github.com/1mb-dev/markgo`
- **Go**: upgraded from 1.25 to 1.26 (go.mod, CI, Docker images)
- **golangci-lint**: bumped to v2.9.0 for Go 1.26 compatibility
- **Dependencies**: updated 17 indirect deps (sonic 1.15, quic-go 0.59, otel 1.40, go-redis 9.17, x/crypto 0.48, x/net 0.50)
- **Version injection**: `AppVersion` is now a single ldflags-injected var — health, logs, CLI, and `--version` all read from the same source

### Fixed

- Stale `cmd/server` references in docker-compose, scripts, and STRESS_TESTING.md
- WebStress references updated to Lobster (current project name)
- `AppVersion` constant was stuck at v3.1.0 — now injected at build time

### Removed

- Unused Codecov integration from CI workflow
- Redundant `serve.Version` variable (consolidated into `constants.AppVersion`)

---

## [3.4.0] - 2026-02-13

UX cohesion, responsive hardening, and auth flow resilience across the SPA.

### Added

- Context-aware UI: compose gated behind auth, visitors see subscribe button in bottom nav
- Subscribe popover for non-authenticated users (header + bottom nav trigger)
- SPA router syncs `data-authenticated` across navigations, dispatches `auth:statechange` on transitions
- Login form event delegation — SPA-swapped auth gate forms now work without full reload
- Offline queue CSRF sentinel (`failed: -1`) distinguishes "no token" from "nothing to drain"
- Design language documentation for responsive cohesion patterns (`docs/design.md`)

### Changed

- Header actions consolidated: search + subscribe hidden on mobile (available in bottom nav/footer)
- Thought cards: accent bar, improved touch targets, better visual hierarchy
- Popover sizing standardized across login, search, subscribe, and theme popovers
- Upload status hint moved below controls row as fine-print text (better mobile readability)
- Bottom nav subscribe button scrolls before opening popover (matches footer pattern)
- FAB keyboard shortcut (Cmd/Ctrl+N) now registers on both initial auth and reactive auth paths
- Compose sheet uses `initialized` guard to prevent double listener registration on reactive auth
- Active link highlighting consolidated in navigation module (removed duplicate from router)

### Fixed

- CSRF sync after reactive login: awaited before dispatching `auth:authenticated` (closes race window)
- CSRF sync failure now surfaces actionable warning toast instead of silent swallow
- Session expiry fallback changed from `/login` (404) to `window.location.reload()`
- `drainQueue()` guards `openDB()` with try-catch, nil-guards `db.close()` in finally block
- `syncQueue()` wraps `getQueueCount()` in try-catch for IndexedDB unavailability
- Empty catch blocks replaced with `console.debug`/`console.warn` logging (navigation, offline-queue)
- Per-item queue drain errors now logged before stopping

---

## [3.3.0] - 2026-02-13

Article asset uploads, reactive auth, brand identity, and security hardening across the board.

### Added

**Article Asset Uploads**
- Slug-scoped file uploads: images, PDFs, and other assets stored per-article
- Upload UI in compose page with save-first guard, multi-type support, and progress feedback
- Extension-based blocklist (19 executable/script/HTML types) with case-insensitive matching
- Filepath containment check prevents directory traversal attacks
- Random 4-byte hex suffix in filenames prevents collision
- Upload directory writability probe at startup with warning on failure
- Dynamic `maxFileSize` from server config (no hardcoded client-side limit)
- `Content-Disposition: inline` for images, `attachment` for all other uploaded types

**Reactive Authentication**
- Login without page reload — DOM swap preserves SPA state
- Draft recovery toast after login (unsaved work detected)
- Popover module with AbortController lifecycle cleanup
- Search + subscribe header popovers

**Admin & Drafts**
- Admin dashboard with clickable stat tiles and Edit action buttons
- `/admin/writing` page with direct edit links to published articles
- One-click publish from drafts list with fade animation
- Edit link on published article pages

**Compose Enhancements**
- Draft-first compose: two buttons (Save Draft / Publish) replace checkbox
- Full compose auto-save with localStorage failure warning
- Quick compose 401 auto-login flow

**Brand Identity**
- Bean Brace brand: logo, favicon, Open Graph images

### Changed

- `fallbackErrorHTML` extracted to `internal/errors.FallbackErrorHTML` (shared between handlers and recovery middleware)
- 3 missing templates added to `requiredTemplates` startup validation (admin_home, category, tag)
- Upload route registers even when directory creation fails (Gin static serves existing files)
- Frontend CSS deduplication and layout consolidation
- Active link management consolidated in navigation module (removed duplicate from router)
- Button hover polish: prevent blue-on-blue text

### Fixed

- CSRF sync after reactive auth DOM swap (popover destroy + fresh token fetch)
- Bare `catch {}` blocks replaced with proper error logging (drafts, compose-sheet)
- Double-invocation guard on draft card removal animation
- `og:image` default wired correctly with deterministic meta tag ordering
- Nav active states, header consistency, tag ordering, article footer

### Security

- Upload blocklist expanded to 19 types (scripts, HTML-renderable, Java archives)
- Upload filepath containment via `filepath.Abs` + prefix check
- Upload config validation: empty path rejected, max size enforced
- `X-Content-Type-Options: nosniff` on all uploaded files
- Popover AbortController cleanup prevents event listener leaks

### Testing

- 28 upload security tests: no-extension, case-insensitive blocking, all 19 blocked extensions
- HandleSubmit/HandleEdit: valid, missing-slug, empty-title, frontmatter-error, write-error paths
- refreshCSRFToken: success, cookie-missing, cookie-empty, invalid-format paths
- injectAuthState: authenticated/unauthenticated paths
- PublishDraft reload-failure path test
- AdminHome, Writing, formatDuration, HumansTxt handler tests
- UploadConfig boundary tests (exactly-at-limit, over-limit, empty-path)
- Coverage: 52% → 58.7%

### Removed

- 6 unused `logo-*.png` theme assets (~78KB)
- Dead Twitter meta comment from base.html
- Stale draft-publishing comment from article service
- Duplicate `updateActiveLinks` from SPA router

---

## [3.2.0] - 2026-02-13

Semantic HTML, SEO, admin redesign, and security hardening. Web standards compliance across the board.

### Added

**SEO & Structured Data**
- Canonical URLs on all public pages with conditional rendering (empty on 404/admin/compose)
- Visible breadcrumb navigation with JSON-LD BreadcrumbList schema
- JSON-LD structured data: BlogPosting (articles), CollectionPage (listings), WebSite (home)
- Open Graph and meta description on all page types

**Admin Dashboard**
- Redesigned admin dashboard consistent with blog UX (card-based layout)
- Admin popover in header with Dashboard, Drafts, Sign out
- Auth-aware UI across all pages (login/admin popover based on session state)
- Sample articles section with one-click creation

**Public Compose**
- Compose page accessible without authentication (login deferred to publish)
- Compose link in header nav when admin is configured
- FAB (floating action button) visible for all users when admin configured
- Dynamic CTA: "Publish" / "Save Draft" / "Update" based on draft checkbox and edit state
- Fetch-based form submit with 401/403 handling (toast + login popover trigger)

**PWA**
- Share target in web manifest for receiving shared content

### Changed

- Semantic HTML: single `<h1>` per page, proper heading hierarchy, `<section>`/`<article>` elements
- 404/offline page CSS class renamed from `error-page` to `error-content` (fixes layout collision with body class)
- SessionAware middleware generates CSRF tokens for unauthenticated visitors (enables login popover on all pages)
- SPA router syncs CSRF meta tag and hidden inputs after content swap (prevents SPA desync)
- Compose error responses shown via toast instead of DOM swap (preserves event listeners)

### Security

- CSRF cookie reuse validates token format (64-char hex) before accepting
- CSRF cookie max-age refreshed on reuse to prevent silent expiry
- `isValidCSRFToken()` rejects corrupted, truncated, or injected cookie values

### Removed

- Editorial and bold theme stubs (unused CSS)
- Stale CDN references in design docs

---

## [3.1.0] - 2026-02-12

MarkGo reimagined as a blogging companion app. SPA navigation, installable PWA, mobile-native UX, quick capture, offline compose. Single binary with embedded web assets — no filesystem setup required.

### Added

**SPA & Navigation**
- App shell router with instant content swaps (Turbo Drive pattern — fetch HTML, DOMParser, swap `<main>`)
- Prefetch on hover (65ms delay, 5-entry cache, 30s TTL)
- CSS-only progress bar with prefers-reduced-motion support
- History management with redirect detection and same-page guard

**PWA & Offline**
- Service Worker with 3-tier caching: precache (offline.html), stale-while-revalidate (static), network-first (HTML)
- Installable PWA with dynamic web manifest generated from config
- Offline compose queue via IndexedDB with auto-sync on reconnect
- Install prompt with visit count threshold and 30-day dismiss

**Mobile-Native UX**
- Bottom navigation (5-item tab bar, hidden on desktop)
- Full-screen search overlay (mobile) / centered modal (desktop, Cmd/Ctrl+K)
- Visual viewport handling for iOS keyboards
- Dynamic theme-color meta tag from computed background

**Quick Capture**
- Floating action button (FAB) with compose sheet overlay
- Quick publish API (POST /compose/quick → JSON response)
- Auto-save drafts to localStorage with 2s debounce and recovery
- Optimistic feed update (prepend card on publish)
- Keyboard shortcut: Cmd/Ctrl+N

**Compose & Editing**
- Article editing with CSRF protection and atomic file writes (temp+rename)
- Server-side markdown preview with live toggle
- Image upload with drag-and-drop and content type detection
- Draft management page with edit links
- Description and categories in compose form

**Accessibility**
- Skip-to-content link
- SPA route announcer (`aria-live="polite"`)
- Screen reader labels on all form inputs
- Color theme picker with `role="radiogroup"` semantics
- Focus management after content swaps

**Frontend Architecture**
- ES modules: app.js entry + 9 shell modules + 4 page modules (replaces 590-line IIFE)
- Self-hosted fonts and highlight.js (zero CDN dependencies)
- Design token system in CSS custom properties (all colors, spacing, typography)
- Theme popover: Light/Dark/Auto mode + 5 color presets
- Toast notification system

**About Page**
- Config-driven unified about page (avatar, tagline, bio, location, 5 social platforms)
- Bio from `articles/about.md` or `ABOUT_BIO` config
- Contact: mailto link (email only) or SMTP form
- `/contact` → 301 redirect to `/about#contact`

**Backend**
- Go embed: templates and static assets compiled into binary
- Filesystem-first fallback: override embedded assets with `STATIC_PATH`/`TEMPLATES_PATH`
- Session-based authentication replacing BasicAuth
- Typed error system replacing string comparison
- Feed service extracted from handlers
- 11 focused handler types (from 2 monolithic handlers)

**CLI**
- `markgo new --type thought` and `markgo new --type link` quick-post commands

### Changed

- `/articles` renamed to `/writing` throughout
- Content types (article/thought/link) inferred automatically from frontmatter
- Feed page replaces homepage with type-specific card templates
- All CSS converted to mobile-first (320px base → 481px → 769px → 1025px)
- Admin CSS converted from max-width to min-width breakpoints
- All `innerHTML` replaced with DOM API (DOMParser, createElementNS)
- Pagination centralized with page clamping
- SEO URLs: `/article/` → `/articles/` in sitemap and schema

### Removed

- **Export command** — `markgo export` and static site generation removed (MarkGo requires a backend)
- **Deploy workflow** — `.github/workflows/deploy.yml` deleted
- **Giscus comments** — Third-party comment system removed; replaced with "Reply by email" link
- **Handler-level cache** — obcache removed from handlers (article service cache remains)
- **CDN dependencies** — All fonts and highlight.js self-hosted
- **Analytics config** — Dead `ANALYTICS_*` fields removed
- **Composed facade** — Replaced with direct handler routing
- **~4,000 lines of legacy CSS** — Rebuilt on design tokens
- **~1,000 lines of test bloat** — Mocks now return canned data

### Fixed

- Content negotiation: `Accept: */*` correctly returns HTML
- CSRF token generation failure aborts 500 (prevents empty-token bypass)
- Slug validation with length limits on URL params
- Template parse errors include actual Go error detail
- `NewPagination` guards against division by zero
- Silent error swallowing replaced with structured logging
- Race condition in cache counter increments (atomic ops)
- Cache goroutine leak (cleanup via `stopCh` channel)

### Security

- CSRF double-submit cookie on all compose routes (SameSite=Strict, constant-time compare)
- Slug regex prevents CRLF injection in redirects
- Image upload validates content type via `http.DetectContentType`
- Atomic file writes prevent partial content on disk
- Rate limiting excludes static assets (prevents false positives)

**98 commits since v2.3.1**

---

## [2.3.1] - 2026-02-04

### Fixed

- **78 golangci-lint issues resolved**: httpNoBody (25), importShadow (14), hugeParam (8), paramTypeCombine (3), unnecessaryBlock (3), errcheck (3), gosec G602 (1), gocyclo (1), emptyStringTest (1), misspell (1), revive naming (1), sprintfQuotedString nolint (3)
- **Contact page title**: Now includes blog title suffix consistent with all other pages
- **Page header layout inconsistency**: Standardized all pages to full-width hero pattern (categories, tags, contact, about)
- **Page header spacing**: Added breathing space between hero sections and body content across all breakpoints
- **Navbar tagline overflow**: Removed fallback to long description; empty tagline renders nothing
- **Placeholder GitHub links**: Replaced `@yourusername` in contact and about templates with actual project URL

### Changed

- **Serve command refactored**: Extracted `setupServer` and `configureGinMode` to reduce `Run()` complexity (gocyclo fix)
- **Export command**: `ExportConfig` renamed to `Config` to avoid package stutter (`export.Config`)

---

## [2.3.0] - 2026-02-04

### Added

- **BLOG_TAGLINE config**: Concise navbar branding separate from full blog description
- **Mobile-first CSS architecture**: Complete design system with CSS custom properties, breakpoints at 481px/769px/1025px
- **Theme system**: Independent light/dark mode toggle and color presets (default, ocean, forest, sunset, berry)
- **FOUC prevention**: Inline script in `<head>` reads localStorage before render
- **Article repository tests** (`repository_test.go`): LoadAll, GetBySlug, GetByTag, GetByCategory, slug generation, reading time
- **Search service tests** (`search_test.go`): Basic search, scoring, filters, suggestions, stop words
- **Cache coordinator tests** (`cache_test.go`): CRUD, concurrent access with race detector, shutdown cleanup
- **Content processor tests** (`content_test.go`): Markdown processing, excerpts, duplicate titles, image/link extraction
- **CI lint step**: golangci-lint in CI with `only-new-issues: true`
- **CI coverage threshold**: Build fails if coverage drops below 45%

### Changed

- **Unified color palette**: Replaced amber accent and rainbow gradients with restrained monochrome system — accent is now a lighter variant of each theme's primary hue
- **About page sidebar**: 6 hardcoded gradient cards reduced to 1 accent (profile) + 5 neutral cards with borders
- **Social share buttons**: Platform-specific brand colors replaced with `var(--color-primary)` for consistency
- **Tech icons**: Individual brand colors standardized to `var(--color-primary-dark)`
- **Tag cloud**: Filled blue pills changed to outlined style matching article card tags
- **JS showMessage**: Hardcoded hex colors replaced with CSS custom property reads (with fallback values)
- **golangci-lint v1 to v2 migration**: Config schema updated to v2 format, action upgraded to v7 with golangci-lint v2.8.0
- **quic-go updated** to v0.57.0 (resolves CVE)
- **GitHub Actions pinned**: `softprops/action-gh-release` pinned to SHA
- **Documentation accuracy**: Fixed broken links, stale coverage numbers, nonexistent Makefile targets, wrong PORT defaults, and obsolete binary references

### Fixed

- **YAML injection in article creation**: `SanitizeForYAML()` escapes backslashes and newlines
- **Cache race condition**: Counter increments now use `atomic.AddInt64` instead of mutating under `RLock`
- **Cache goroutine leak**: Cleanup goroutine stops cleanly via `stopCh` channel
- **Navbar horizontal overflow**: Prevented on mobile viewports
- **Color theme and dark mode separation**: Independent `data-theme` and `data-color-theme` attributes
- **Small-phone spacing**: Restored via `min-width: 481px` breakpoint
- **CLI hardening**: `serve --help`/`--port`, hardened export flags, wired build info
- **CI ldflags**: Aligned with constants package

---

## [2.2.0] - 2025-10-24

### Major Changes

**Stress Testing Tool Graduation:**
- **WebStress** - Independent stress testing tool (graduated from examples/stress-test/)
  - Migrated to standalone repository: https://github.com/vnykmshr/lobster
  - Enhanced with clean architecture and comprehensive documentation
  - Generalized to work with any web application (not just MarkGo)
  - Added migration guide: examples/STRESS_TESTING.md

### Added

**Operational Excellence:**
- **Operational Runbook** (docs/RUNBOOK.md) - Comprehensive 1,000+ line guide
  - Incident response procedures (P1/P2/P3 classification)
  - Troubleshooting guides for common issues (service won't start, high memory, slow responses)
  - Health check protocols and monitoring recommendations
  - Rollback procedures with timing estimates
  - Performance baseline metrics and degradation indicators
  - Emergency contacts and escalation paths

- **Pre-Release Checklist** (.github/RELEASE_CHECKLIST.md)
  - 13-step comprehensive release validation process
  - Docker build verification steps
  - CI/CD workflow validation
  - Post-release validation procedures
  - Emergency rollback instructions
  - Prevents regressions (learned from Dockerfile path issue)

- **Dependency Automation** (.github/dependabot.yml)
  - Weekly automated dependency update PRs
  - Go modules, GitHub Actions, and Docker updates
  - Grouped minor/patch updates to reduce PR noise

**Test Coverage:**
- **Handler tests** (internal/handlers/article_test.go) - 575 new test lines
  - Article viewing by slug (valid, not found, empty)
  - Articles listing with pagination
  - Tag/category filtering (including URL encoding)
  - Search functionality (query, empty, special chars)
  - Home, tags, and categories pages
  - Table-driven test patterns for maintainability
  - **Coverage improvement: 14.1% → 50.1%** (+36 percentage points)

### Changed

- **Dependencies**: Updated 33 outdated packages (all tests passing)
  - gin-gonic/gin: v1.10.1 → v1.11.0
  - stretchr/testify: v1.10.0 → v1.11.1
  - redis/go-redis/v9: v9.12.1 → v9.14.1
  - prometheus/client_golang: v1.23.0 → v1.23.2
  - vnykmshr/goflow: v1.0.0 → v1.0.3
  - vnykmshr/obcache-go: v1.0.2 → v1.0.3
  - golang.org/x/crypto: v0.39.0 → v0.43.0 (security)
  - golang.org/x/net: v0.41.0 → v0.46.0 (security)

- **Documentation**: Comprehensive cleanup and simplification
  - Updated README.md binary size (38MB → ~27MB)
  - Moved status reports to historical documentation
  - Pruned outdated documentation
  - Simplified structure for better maintainability

### Removed

- **examples/stress-test/**: Graduated to independent WebStress project
  - 6 files removed (~50KB of code)
  - Replaced with migration guide (examples/STRESS_TESTING.md)
  - Full functionality preserved in https://github.com/vnykmshr/lobster

### Fixed

- **Dockerfile build path**: Updated from `cmd/server` to `cmd/markgo` (critical regression)
- **Discovered**: Article not found returns 200 (error page), not 404 (documented in tests)

### Maintenance

- Cleaned 7.5MB of local artifacts (temp_articles/, dist/)
- All tests passing with updated dependencies
- CI/CD pipelines verified and passing
- Documentation hygiene improvements

**Hygiene Score Improvement: 78/100 → 91/100** (+13 points)

**Commits in this release:** 8
- Week 1 critical hygiene fixes
- 33 dependency updates with comprehensive testing
- Operational documentation (runbook, checklist)
- Handler test coverage improvements
- Documentation cleanup and simplification
- WebStress graduation

---

## [2.1.0] - 2025-10-23

### Major Simplifications

This release focuses on "less code, same functionality" - removing over-engineering
and bloat while maintaining full production features.

### Changed

- **Unified CLI**: Consolidated 5 separate binaries into single `markgo` binary with subcommands
  - `markgo serve` - Start the server (default command)
  - `markgo init` - Initialize new blog
  - `markgo new` - Create new article
  - Aliases: `server`, `start` → `serve`; `new-article` → `new`

- **SEO Service Simplification**: Converted stateful service to stateless utility (~19% reduction)
  - Removed lifecycle management (Start/Stop methods)
  - Removed sitemap caching with mutexes (on-demand generation)
  - Consolidated 3 files (service.go, metatags.go, schema.go) into single seo.go
  - Total: 727 lines removed (46% smaller)

- **Admin Interface Cleanup**: Removed bloat and dead code (~27% reduction)
  - Removed emoji icons from admin routes
  - Removed non-functional SetLogLevel endpoint
  - Removed questionable CompactMemory endpoint
  - Removed placeholder SEO admin endpoint
  - Total: 152 lines removed

- **Middleware Consolidation**: Streamlined middleware stack
  - Removed 3 unused middleware functions (RequestID, Timeout, Compress)
  - Merged performance.go into middleware.go
  - Cleaned up function signatures (removed unused parameters)
  - Total: 56 lines removed

- **Config Validation Simplification**: Drastically simplified validation system (~27% reduction)
  - From 1,103 lines to 802 lines
  - Removed duplicate validation logic
  - Total: 301 lines removed

- **Article Service**: Removed unnecessary lazy loading complexity (~38% reduction)
  - From 305 lines to 190 lines
  - Simpler, more direct article loading
  - Total: 115 lines removed

- **Build System**: Simplified Makefile dramatically (~79% reduction)
  - From 660 lines to 136 lines
  - Removed stress-test (moved to examples/)
  - Clearer, more maintainable build targets
  - Total: 524 lines removed

### Removed

- Template hot-reload feature (fsnotify dependency removed)
- Article lazy loading infrastructure
- SEO service lifecycle management
- 3 unused middleware functions
- Dead admin endpoints
- Outdated CLI package documentation

### Fixed

- CI workflow updated for unified CLI structure
- Build paths corrected (cmd/server → cmd/markgo)
- ldflags injection into correct package path
- Documentation updated throughout for new CLI

### Added

- Unified CLI with subcommand architecture
- Comprehensive release documentation
- Updated getting started guide

### Technical Details

**Total Impact:**
- ~1,800+ lines of code removed
- 5 binaries → 1 unified CLI
- 3 SEO files → 1
- 2 middleware files → 1
- All tests passing (17.9% coverage, appropriate for scale)
- Binary size: ~27MB (optimized)
- Memory footprint: ~30MB (unchanged)
- Startup time: <1 second (unchanged)

**Commits in this release:** 12
- 10 simplification/refactoring commits
- 1 documentation update
- 1 CI workflow fix

## [2.0.0] - 2025-10-22

### Added
- Initial v2.0.0 release with modern Go architecture
- File-based blog engine with Markdown support
- SEO automation (sitemaps, Schema.org, Open Graph)
- Full-text search and RSS/JSON feeds
- Docker deployment support
- Admin interface with metrics
- Rate limiting and security middleware

---

For detailed commit history, see: https://github.com/1mb-dev/markgo/commits/main
