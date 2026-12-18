package compose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/1mb-dev/markgo/internal/errors"
	slugutil "github.com/1mb-dev/markgo/internal/slug"
)

func TestCreatePost_Thought(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	slug, err := svc.CreatePost(&Input{
		Content: "Just a quick thought about Go.",
	})

	require.NoError(t, err)
	assert.Contains(t, slug, "thought-")

	// Verify file exists
	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	require.Len(t, files, 1)

	content, err := os.ReadFile(files[0])
	require.NoError(t, err)

	s := string(content)
	assert.Contains(t, s, "---")
	assert.Contains(t, s, "slug: thought-")
	assert.NotContains(t, s, "title:")
	assert.Contains(t, s, "author: Test Author")
	assert.Contains(t, s, "Just a quick thought about Go.")
}

func TestCreatePost_Link(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	slug, err := svc.CreatePost(&Input{
		Title:   "Interesting Read",
		Content: "This article is worth checking out.",
		LinkURL: "https://example.com/article",
		Tags:    "tech, reading",
	})

	require.NoError(t, err)
	assert.Equal(t, "interesting-read", slug)

	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	require.Len(t, files, 1)

	content, err := os.ReadFile(files[0])
	require.NoError(t, err)

	s := string(content)
	assert.Contains(t, s, "title: Interesting Read")
	assert.Contains(t, s, "link_url: https://example.com/article")
	assert.Contains(t, s, "- tech")
	assert.Contains(t, s, "- reading")
}

func TestCreatePost_Article(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	slug, err := svc.CreatePost(&Input{
		Title:   "Getting Started with Go",
		Content: "Go is a statically typed language...",
		Tags:    "golang, tutorial",
		Draft:   true,
	})

	require.NoError(t, err)
	assert.Equal(t, "getting-started-with-go", slug)

	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	require.Len(t, files, 1)

	content, err := os.ReadFile(files[0])
	require.NoError(t, err)

	s := string(content)
	assert.Contains(t, s, "title: Getting Started with Go")
	assert.Contains(t, s, "draft: true")
	assert.Contains(t, s, "Getting Started with Go")
}

func TestCreatePost_EmptyTags(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "")

	slug, err := svc.CreatePost(&Input{
		Content: "No tags here.",
	})

	require.NoError(t, err)
	assert.Contains(t, slug, "thought-")

	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	require.Len(t, files, 1)

	content, err := os.ReadFile(files[0])
	require.NoError(t, err)

	s := string(content)
	// Should not contain tags or author when empty
	assert.NotContains(t, s, "tags:")
	assert.NotContains(t, s, "author:")
}

func TestLoadArticle(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	// Create a post first
	slug, err := svc.CreatePost(&Input{
		Title:       "Test Article",
		Description: "A test article description",
		Content:     "Some markdown **content** here.",
		LinkURL:     "https://example.com",
		Tags:        "go, test",
		Categories:  "programming, tutorials",
		Draft:       true,
	})
	require.NoError(t, err)

	// Load it back
	input, err := svc.LoadArticle(slug)
	require.NoError(t, err)

	assert.Equal(t, "Test Article", input.Title)
	assert.Equal(t, "A test article description", input.Description)
	assert.Equal(t, "Some markdown **content** here.", input.Content)
	assert.Equal(t, "https://example.com", input.LinkURL)
	assert.Contains(t, input.Tags, "go")
	assert.Contains(t, input.Tags, "test")
	assert.Contains(t, input.Categories, "programming")
	assert.Contains(t, input.Categories, "tutorials")
	assert.True(t, input.Draft)
}

func TestLoadArticle_NotFound(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "")

	_, err := svc.LoadArticle("nonexistent")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "article not found")
}

func TestUpdateArticle(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	// Create a post
	slug, err := svc.CreatePost(&Input{
		Title:   "Original Title",
		Content: "Original content.",
		Tags:    "go",
	})
	require.NoError(t, err)

	// Update it with description and categories
	_, err = svc.UpdateArticle(slug, &Input{
		Title:       "Updated Title",
		Description: "Updated description for SEO",
		Content:     "Updated content with **markdown**.",
		Tags:        "go, updated",
		Categories:  "tech, tutorials",
		Draft:       true,
	})
	require.NoError(t, err)

	// Load it back and verify
	input, err := svc.LoadArticle(slug)
	require.NoError(t, err)

	assert.Equal(t, "Updated Title", input.Title)
	assert.Equal(t, "Updated description for SEO", input.Description)
	assert.Equal(t, "Updated content with **markdown**.", input.Content)
	assert.Contains(t, input.Tags, "updated")
	assert.Contains(t, input.Categories, "tech")
	assert.Contains(t, input.Categories, "tutorials")
	assert.True(t, input.Draft)
}

func TestUpdateArticle_PreservesMetadata(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	// Create a post
	slug, err := svc.CreatePost(&Input{
		Title:   "Metadata Test",
		Content: "Content here.",
	})
	require.NoError(t, err)

	// Update only content
	_, err = svc.UpdateArticle(slug, &Input{
		Title:   "Metadata Test",
		Content: "New content.",
	})
	require.NoError(t, err)

	// Verify the file still has slug, date, and author
	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	require.Len(t, files, 1)

	content, err := os.ReadFile(files[0])
	require.NoError(t, err)

	s := string(content)
	assert.Contains(t, s, "slug: "+slug)
	assert.Contains(t, s, "author: Test Author")
	assert.Contains(t, s, "date:")
	assert.Contains(t, s, "New content.")
}

func TestLoadArticle_FilenameFallback(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "")

	// Write a pre-existing article without slug: in frontmatter (like articles created before compose)
	content := "---\ntitle: \"Welcome to MarkGo\"\ndate: 2024-01-15T10:00:00Z\ndraft: false\n---\n\nWelcome content here.\n"
	err := os.WriteFile(filepath.Join(dir, "2024-01-15-welcome-to-markgo.md"), []byte(content), 0o644)
	require.NoError(t, err)

	// Load by filename-derived slug (no frontmatter slug: field)
	input, err := svc.LoadArticle("welcome-to-markgo")
	require.NoError(t, err)
	assert.Equal(t, "Welcome to MarkGo", input.Title)
	assert.Equal(t, "Welcome content here.", input.Content)
}

func TestSlugFromFilename(t *testing.T) {
	tests := []struct {
		filename string
		expected string
	}{
		{"2024-01-15-welcome-to-markgo.md", "welcome-to-markgo"},
		{"2026-02-09-thought-1770657441.md", "thought-1770657441"},
		{"about.md", "about"},
		{"short.md", "short"},
		{"not-a-date-prefix-slug.md", "not-a-date-prefix-slug"}, // non-date hyphens at positions 4,7,10
		{"abcd-ef-gh-my-post.md", "abcd-ef-gh-my-post"},         // letters, not digits
	}

	for _, tt := range tests {
		t.Run(tt.filename, func(t *testing.T) {
			got := slugFromFilename(tt.filename)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestCreatePost_AMA(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	slug, err := svc.CreatePost(&Input{
		Content:    "What is your favorite programming language?",
		Draft:      true,
		Asker:      "Alice",
		AskerEmail: "alice@example.com",
		Type:       "ama",
	})

	require.NoError(t, err)
	assert.Contains(t, slug, "ama-", "AMA submission with no title must use ama- prefix (#44)")

	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	require.Len(t, files, 1)

	content, err := os.ReadFile(files[0])
	require.NoError(t, err)

	s := string(content)
	assert.Contains(t, s, "type: ama")
	assert.Contains(t, s, "asker: Alice")
	assert.Contains(t, s, "asker_email: alice@example.com")
	assert.Contains(t, s, "draft: true")
	assert.Contains(t, s, "What is your favorite programming language?")
}

func TestCreatePost_SlugPrefixByType(t *testing.T) {
	cases := []struct {
		name       string
		inputType  string
		wantPrefix string
	}{
		{"empty type defaults to thought", "", "thought-"},
		{"explicit thought", "thought", "thought-"},
		{"ama", "ama", "ama-"},
		{"link", "link", "link-"},
		{"article", "article", "article-"},
		{"unknown type falls back to neutral post", "unknown-type", "post-"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			svc := NewService(dir, "Test Author")

			slug, err := svc.CreatePost(&Input{
				Content: "Body content with no title here.",
				Type:    tc.inputType,
			})
			require.NoError(t, err)
			assert.True(t, strings.HasPrefix(slug, tc.wantPrefix),
				"Type=%q: want slug prefix %q, got slug %q", tc.inputType, tc.wantPrefix, slug)
		})
	}
}

func TestLoadArticle_AMAFields(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	slug, err := svc.CreatePost(&Input{
		Content:    "What is your favorite programming language?",
		Draft:      true,
		Asker:      "Alice",
		AskerEmail: "alice@example.com",
		Type:       "ama",
	})
	require.NoError(t, err)

	// Load it back and verify AMA-specific fields are restored
	input, err := svc.LoadArticle(slug)
	require.NoError(t, err)
	assert.Equal(t, "Alice", input.Asker)
	assert.Equal(t, "alice@example.com", input.AskerEmail)
	assert.Equal(t, "ama", input.Type)
	assert.True(t, input.Draft)
	assert.Equal(t, "What is your favorite programming language?", input.Content)
}

func TestCreatePost_PageType_RequiresSlug(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	_, err := svc.CreatePost(&Input{
		Type:    "page",
		Title:   "About",
		Content: "Page body.",
	})

	assert.Error(t, err, "page with empty slug should fail")
	assert.Contains(t, err.Error(), "slug")

	// No file should have been written.
	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	assert.Empty(t, files)
}

// TestCreatePost_RejectsInvalidSlug pins the v3.22.0 fix: page-slug validation
// lives in CreatePost (the chokepoint), not just the form handler — so the
// quick-publish JSON path (which never ran validatePageInput) can no longer slip
// a reserved or malformed slug through. No file is written on rejection.
func TestCreatePost_RejectsInvalidSlug(t *testing.T) {
	tests := []struct {
		name string
		slug string
	}{
		{"reserved feed", "feed"},
		{"reserved index", "index"},
		{"uppercase and space", "About Page"},
		{"consecutive hyphens", "bad--slug"},
		{"path traversal", "../etc"},
		{"empty", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			svc := NewService(dir, "Test Author")

			_, err := svc.CreatePost(&Input{
				Type:    "page",
				Slug:    tt.slug,
				Title:   "A Page",
				Content: "Page body.",
			})

			require.Error(t, err, "invalid page slug must be rejected")
			assert.ErrorIs(t, err, apperrors.ErrValidation, "must wrap ErrValidation so handlers map it to 400")
			files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
			assert.Empty(t, files, "no file should be written when the slug is rejected")
		})
	}
}

func TestCreatePost_PageType_UsesExplicitSlug(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	slug, err := svc.CreatePost(&Input{
		Type:    "page",
		Slug:    "my-evergreen",
		Title:   "Unrelated Title",
		Content: "Page body.",
	})

	require.NoError(t, err)
	assert.Equal(t, "my-evergreen", slug, "page slug should come from Input.Slug, not slugutil.Generate(Title)")

	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	require.Len(t, files, 1)
	assert.Contains(t, files[0], "-my-evergreen.md", "filename should still carry the date prefix + explicit slug")
}

func TestCreatePost_PageType_OmitsDate(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	_, err := svc.CreatePost(&Input{
		Type:    "page",
		Slug:    "about-the-site",
		Title:   "About",
		Content: "Page body.",
	})
	require.NoError(t, err)

	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	require.Len(t, files, 1)
	content, err := os.ReadFile(files[0])
	require.NoError(t, err)

	s := string(content)
	assert.Contains(t, s, "type: page")
	assert.Contains(t, s, "slug: about-the-site")
	assert.NotContains(t, s, "date:", "page frontmatter should omit date")
}

func TestCreatePost_NonPage_PreservesDateBehavior(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	// Regression: non-page types continue to emit date frontmatter.
	_, err := svc.CreatePost(&Input{
		Type:    "article",
		Title:   "Regular Article",
		Content: "Body.",
	})
	require.NoError(t, err)

	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	require.Len(t, files, 1)
	content, err := os.ReadFile(files[0])
	require.NoError(t, err)
	assert.Contains(t, string(content), "date:")
}

func TestUpdateArticle_PreservesAMAFields(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	slug, err := svc.CreatePost(&Input{
		Content:    "What is your favorite language?",
		Draft:      true,
		Asker:      "Bob",
		AskerEmail: "bob@example.com",
		Type:       "ama",
	})
	require.NoError(t, err)

	// Update content (simulate answering) — don't set Asker/Type in input
	_, err = svc.UpdateArticle(slug, &Input{
		Content: "What is your favorite language?\n\n---\n\nGo, for its simplicity.",
		Draft:   false,
	})
	require.NoError(t, err)

	// Verify AMA metadata survived the update (preserved in frontmatter map)
	input, err := svc.LoadArticle(slug)
	require.NoError(t, err)
	assert.Equal(t, "Bob", input.Asker)
	assert.Equal(t, "bob@example.com", input.AskerEmail)
	assert.Equal(t, "ama", input.Type)
	assert.False(t, input.Draft)
	assert.Contains(t, input.Content, "Go, for its simplicity.")
}

func TestDeletePost(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	// Create a post
	slug, err := svc.CreatePost(&Input{
		Content: "To be deleted.",
		Type:    "ama",
		Asker:   "Bob",
		Draft:   true,
	})
	require.NoError(t, err)

	// Verify file exists
	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	require.Len(t, files, 1)

	// Delete it
	err = svc.DeletePost(slug)
	require.NoError(t, err)

	// Verify file is gone
	files, _ = filepath.Glob(filepath.Join(dir, "*.md"))
	assert.Empty(t, files)
}

func TestDeletePost_NotFound(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "")

	err := svc.DeletePost("nonexistent-slug")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "article not found")
}

func TestGenerateSlug(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"Hello World", "hello-world"},
		{"Getting Started with Go!", "getting-started-with-go"},
		{"  spaces  and  stuff  ", "spaces-and-stuff"},
		{"", ""},
		{"123 Numbers", "123-numbers"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := slugutil.Generate(tt.input)
			// Trim for comparison since our slug may differ slightly
			assert.True(t, strings.HasPrefix(got, tt.expected) || got == tt.expected,
				"slugutil.Generate(%q) = %q, want prefix %q", tt.input, got, tt.expected)
		})
	}
}

func TestCreatePost_BannerWritten_WhenProvided(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	slug, err := svc.CreatePost(&Input{
		Title:     "Banner Post",
		Content:   "Has a banner.",
		Banner:    "/uploads/banner-post/hero.jpg",
		BannerAlt: "Hero image",
	})
	require.NoError(t, err)
	assert.Equal(t, "banner-post", slug)

	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	require.Len(t, files, 1)

	content, err := os.ReadFile(files[0])
	require.NoError(t, err)

	s := string(content)
	assert.Contains(t, s, "banner: /uploads/banner-post/hero.jpg")
	assert.Contains(t, s, "banner_alt: Hero image")
}

func TestCreatePost_BannerOmitted_WhenEmpty(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	_, err := svc.CreatePost(&Input{
		Title:   "No Banner Post",
		Content: "No banner here.",
	})
	require.NoError(t, err)

	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	require.Len(t, files, 1)

	content, err := os.ReadFile(files[0])
	require.NoError(t, err)

	s := string(content)
	assert.NotContains(t, s, "banner:")
	assert.NotContains(t, s, "banner_alt:")
}

func TestCreatePost_BannerAltDroppedWhenBannerEmpty(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	// User typed alt text but never set a banner — alt text alone is
	// meaningless and must not land in frontmatter as an orphan.
	_, err := svc.CreatePost(&Input{
		Title:     "Orphan Test",
		Content:   "Body.",
		Banner:    "",
		BannerAlt: "Stray alt text",
	})
	require.NoError(t, err)

	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	require.Len(t, files, 1)

	content, err := os.ReadFile(files[0])
	require.NoError(t, err)

	s := string(content)
	assert.NotContains(t, s, "banner:")
	assert.NotContains(t, s, "banner_alt:", "banner_alt must not be written without a banner")
}

func TestUpdateArticle_BannerAltDroppedWhenBannerRemoved(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	// Seed an article that has both a banner and alt text.
	slug, err := svc.CreatePost(&Input{
		Title:     "Has Banner",
		Content:   "Body.",
		Banner:    "/uploads/has-banner/hero.jpg",
		BannerAlt: "Hero image",
	})
	require.NoError(t, err)

	// User clicks "Remove banner" but the form still posts the old alt text
	// (the bug this test guards against). Server must drop banner_alt too.
	_, err = svc.UpdateArticle(slug, &Input{
		Title:     "Has Banner",
		Content:   "Body.",
		Banner:    "",
		BannerAlt: "Hero image",
	})
	require.NoError(t, err)

	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	require.Len(t, files, 1)

	content, err := os.ReadFile(files[0])
	require.NoError(t, err)

	s := string(content)
	assert.NotContains(t, s, "banner:")
	assert.NotContains(t, s, "banner_alt:")
}

// TestUpdateArticle_BannerPreservedOnEdit verifies the read-only sketch decision:
// banners with a /static/ path (or absolute URL) round-trip through LoadArticle +
// UpdateArticle untouched as long as the form re-submits the same value via the
// hidden field, even though the form will not offer "upload" / "remove" controls
// for non-uploads-path banners.
func TestUpdateArticle_BannerPreservedOnEdit(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	// Seed an article with a /static/ banner directly on disk.
	content := "---\nslug: editorial\ntitle: \"Editorial Piece\"\nbanner: /static/editorial/hero.jpg\nbanner_alt: \"Editorial hero\"\ndate: 2026-01-15T10:00:00Z\ndraft: false\n---\n\nBody.\n"
	err := os.WriteFile(filepath.Join(dir, "2026-01-15-editorial.md"), []byte(content), 0o644)
	require.NoError(t, err)

	// Load via the same path the edit handler uses.
	loaded, err := svc.LoadArticle("editorial")
	require.NoError(t, err)
	assert.Equal(t, "/static/editorial/hero.jpg", loaded.Banner)
	assert.Equal(t, "Editorial hero", loaded.BannerAlt)

	// Simulate an edit that doesn't touch the banner: same Banner/BannerAlt
	// submitted (the hidden field round-trips the existing value).
	_, err = svc.UpdateArticle("editorial", &Input{
		Title:     "Editorial Piece (edited)",
		Content:   "Body with edits.",
		Banner:    loaded.Banner,
		BannerAlt: loaded.BannerAlt,
	})
	require.NoError(t, err)

	// Reload and verify the /static/ path survived.
	reloaded, err := svc.LoadArticle("editorial")
	require.NoError(t, err)
	assert.Equal(t, "/static/editorial/hero.jpg", reloaded.Banner)
	assert.Equal(t, "Editorial hero", reloaded.BannerAlt)
	assert.Equal(t, "Editorial Piece (edited)", reloaded.Title)
}

// TestCreatePost_AMAQuestionInFrontmatter verifies a new AMA stores its
// question in frontmatter (not the body) so the answer never shares the
// card's data path.
func TestCreatePost_AMAQuestionInFrontmatter(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	slug, err := svc.CreatePost(&Input{
		Question: "Which decision aged exceptionally well?",
		Asker:    "Hemant",
		Type:     "ama",
		Draft:    true,
	})
	require.NoError(t, err)
	assert.Contains(t, slug, "ama-")

	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	require.Len(t, files, 1)
	content, err := os.ReadFile(files[0])
	require.NoError(t, err)

	s := string(content)
	assert.Contains(t, s, "question: Which decision aged exceptionally well?")
	assert.Contains(t, s, "type: ama")
	assert.Contains(t, s, "draft: true")
	// Body is empty for an unanswered submission — the question lives only in
	// frontmatter.
	body := strings.SplitN(s, "---", 3)[2]
	assert.Empty(t, strings.TrimSpace(body))
}

// TestLoadUpdateArticle_PreservesQuestion is the silent-drop guard: the AMA
// question must survive a LoadArticle→UpdateArticle round-trip, including an
// edit that doesn't carry the question back (the edit form renders it
// read-only and does not resubmit it).
func TestLoadUpdateArticle_PreservesQuestion(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Test Author")

	// Submit (question in frontmatter, empty body).
	slug, err := svc.CreatePost(&Input{
		Question: "What is your take on plain files over a database?",
		Asker:    "Bob",
		Type:     "ama",
		Draft:    true,
	})
	require.NoError(t, err)

	loaded, err := svc.LoadArticle(slug)
	require.NoError(t, err)
	assert.Equal(t, "What is your take on plain files over a database?", loaded.Question)
	assert.Empty(t, loaded.Content)

	// Answer it: body becomes the answer, draft cleared. The question rides in
	// frontmatter; the answer flow does not re-set it.
	_, err = svc.UpdateArticle(slug, &Input{
		Content: "Plain files win on backup, portability, and forkability.",
		Type:    "ama",
		Draft:   false,
	})
	require.NoError(t, err)

	answered, err := svc.LoadArticle(slug)
	require.NoError(t, err)
	assert.Equal(t, "What is your take on plain files over a database?", answered.Question,
		"question must survive an UpdateArticle that does not carry it (preserve-on-empty)")
	assert.Equal(t, "Plain files win on backup, portability, and forkability.", answered.Content)
	assert.False(t, answered.Draft)
}

// Title and description are frontmatter, written verbatim; each is capped in
// characters, so a limit of multibyte text is still accepted.
func TestFieldLengthLimits(t *testing.T) {
	long := strings.Repeat("a", 501)
	atLimit := strings.Repeat("é", 500)
	for _, tc := range []struct {
		name  string
		input Input
		field string
	}{
		{"title over", Input{Title: long, Content: "body"}, "title"},
		{"description over", Input{Title: "T", Description: long, Content: "body"}, "description"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			svc := NewService(dir, "Author")

			_, err := svc.CreatePost(&tc.input)
			require.ErrorIs(t, err, apperrors.ErrValidation)
			assert.Contains(t, err.Error(), tc.field)
			files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
			assert.Empty(t, files, "nothing is written")

			slug, err := svc.CreatePost(&Input{Title: "Existing", Content: "body"})
			require.NoError(t, err)
			_, err = svc.UpdateArticle(slug, &tc.input)
			require.ErrorIs(t, err, apperrors.ErrValidation)
		})
	}

	svc := NewService(t.TempDir(), "Author")
	_, err := svc.CreatePost(&Input{Title: atLimit, Description: atLimit, Content: "body"})
	require.NoError(t, err)
}

// A stored value over the limit (a hand-written article) still round-trips:
// publishing a draft or answering an AMA passes stored fields back unchanged.
// Only a changed value is held to the limit.
func TestUpdateArticle_StoredOverLongValueRoundTrips(t *testing.T) {
	dir := t.TempDir()
	long := strings.Repeat("d", 600)
	body := "---\ntitle: Hand written\ndescription: " + long + "\ndraft: true\n---\n\nBody.\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "2026-01-01-hand-written.md"), []byte(body), 0o600))
	svc := NewService(dir, "Author")

	input, err := svc.LoadArticle("hand-written")
	require.NoError(t, err)
	require.Equal(t, long, input.Description)
	input.Draft = false
	_, err = svc.UpdateArticle("hand-written", input)
	require.NoError(t, err, "publishing must not reject the stored description")

	input.Description = long + "x"
	_, err = svc.UpdateArticle("hand-written", input)
	require.ErrorIs(t, err, apperrors.ErrValidation, "a changed over-long description is new input")
}

// A text input strips newlines from its value, so an edit form posts a stored
// block-scalar description back without them: that is not new input.
func TestUpdateArticle_BrowserStrippedBlockScalarRoundTrips(t *testing.T) {
	dir := t.TempDir()
	line := strings.Repeat("w", 60)
	var folded, literal strings.Builder
	for range 10 {
		folded.WriteString("  " + line + "\n")
		literal.WriteString("  " + line + "\n")
	}
	for _, tc := range []struct{ name, block string }{
		{"folded", ">\n" + folded.String()},
		{"literal", "|\n" + literal.String()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slug := "block-" + tc.name
			body := "---\ntitle: Block " + tc.name + "\nslug: " + slug + "\ndescription: " + tc.block + "---\n\nBody.\n"
			require.NoError(t, os.WriteFile(filepath.Join(dir, slug+".md"), []byte(body), 0o600))
			svc := NewService(dir, "Author")

			stored, err := svc.LoadArticle(slug)
			require.NoError(t, err)
			require.Greater(t, utf8.RuneCountInString(stored.Description), MaxDescriptionLength)

			posted := *stored
			posted.Description = strings.NewReplacer("\r", "", "\n", "").Replace(stored.Description)
			posted.Content = "Edited body."
			_, err = svc.UpdateArticle(slug, &posted)
			require.NoError(t, err, "an edit that only touches the body must save")

			posted.Description = posted.Description[:550]
			_, err = svc.UpdateArticle(slug, &posted)
			require.NoError(t, err, "shortened but still over the limit: no longer than the stored value")

			posted.Description = strings.Repeat("y", 700)
			_, err = svc.UpdateArticle(slug, &posted)
			require.ErrorIs(t, err, apperrors.ErrValidation, "growing past the stored value and the limit is new input")
		})
	}
}

// A title near MaxTitleLength must create a post: its derived slug names the
// file, and a filename over the filesystem's 255 bytes fails the write.
func TestCreatePost_LongTitleSlugFitsFilename(t *testing.T) {
	dir := t.TempDir()
	svc := NewService(dir, "Author")
	title := strings.TrimSpace(strings.Repeat("walking through autumn leaves ", 17)[:MaxTitleLength])

	slug, err := svc.CreatePost(&Input{Title: title, Content: "Body."})
	require.NoError(t, err)
	assert.LessOrEqual(t, len(slug), 100)
	assert.True(t, strings.HasPrefix(slug, "walking-through-autumn-leaves-"), slug)
	assert.False(t, strings.HasSuffix(slug, "-"), slug)

	loaded, err := svc.LoadArticle(slug)
	require.NoError(t, err)
	assert.Equal(t, title, loaded.Title)
}
