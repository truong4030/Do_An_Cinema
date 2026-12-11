package summarize

import (
	"strings"
	"testing"
	"unicode/utf8"

	"worker-service/internal/models"
)

func TestRSSSummaryUsesContentAndFallsBackToTitle(t *testing.T) {
	article := &models.NewsArticle{
		Title:   "  Fallback title  ",
		Content: "  RSS description  ",
	}

	if got := rssSummary(article); got != "RSS description" {
		t.Fatalf("rssSummary() = %q, want RSS description", got)
	}

	article.Content = "  "
	if got := rssSummary(article); got != "Fallback title" {
		t.Fatalf("rssSummary() with empty content = %q, want Fallback title", got)
	}
}

func TestRSSSummaryTruncatesLongUnicodeContent(t *testing.T) {
	article := &models.NewsArticle{Content: strings.Repeat("điện ảnh ", 100)}

	summary := rssSummary(article)
	if !utf8.ValidString(summary) {
		t.Fatal("rssSummary() returned invalid UTF-8")
	}
	if !strings.HasSuffix(summary, "...") {
		t.Fatal("rssSummary() should indicate truncated content")
	}
	if runeCount := utf8.RuneCountInString(summary); runeCount > 603 {
		t.Fatalf("rssSummary() has %d runes, want at most 603", runeCount)
	}
}
