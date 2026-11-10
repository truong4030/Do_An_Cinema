package datastore

import (
	"context"
	"fmt"

	"migrate-cmd/models"

	"github.com/uptrace/bun"
)

func CreateNewsSummaryTable(ctx context.Context, db *bun.DB) error {
	_, err := db.NewCreateTable().
		Model((*models.NewsSummary)(nil)).
		IfNotExists().
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to create news_summaries table: %w", err)
	}

	// Add is_active column if not exists (for existing tables)
	_, err = db.ExecContext(ctx, `
		ALTER TABLE news_summaries
		ADD COLUMN IF NOT EXISTS is_active BOOLEAN NOT NULL DEFAULT true;
		ALTER TABLE news_summaries
		ADD COLUMN IF NOT EXISTS article_ids TEXT[] NOT NULL DEFAULT '{}';
		ALTER TABLE news_summaries
		ADD COLUMN IF NOT EXISTS source_count INTEGER NOT NULL DEFAULT 0;
		ALTER TABLE news_summaries
		ADD COLUMN IF NOT EXISTS category VARCHAR(100);
		ALTER TABLE news_summaries
		ADD COLUMN IF NOT EXISTS language VARCHAR(20) NOT NULL DEFAULT 'vi';
		ALTER TABLE news_summaries
		ADD COLUMN IF NOT EXISTS tags TEXT[] DEFAULT '{}';
		ALTER TABLE news_summaries
		ADD COLUMN IF NOT EXISTS status VARCHAR(50) NOT NULL DEFAULT 'PUBLISHED';
		ALTER TABLE news_summaries
		ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ;
	`)
	if err != nil {
		return fmt.Errorf("failed to add is_active column to news_summaries table: %w", err)
	}

	// Create indexes
	_, err = db.ExecContext(ctx, `
		CREATE INDEX IF NOT EXISTS idx_news_summaries_status ON news_summaries(status);
		CREATE INDEX IF NOT EXISTS idx_news_summaries_category ON news_summaries(category);
		CREATE INDEX IF NOT EXISTS idx_news_summaries_created_at ON news_summaries(created_at DESC);
	`)
	if err != nil {
		return fmt.Errorf("failed to create indexes on news_summaries table: %w", err)
	}

	return nil
}

func DropNewsSummaryTable(ctx context.Context, db *bun.DB) error {
	_, err := db.NewDropTable().
		Model((*models.NewsSummary)(nil)).
		IfExists().
		Cascade().
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to drop news_summaries table: %w", err)
	}
	return nil
}
