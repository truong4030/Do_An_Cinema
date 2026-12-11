package datastore

import (
	"context"
	"fmt"

	"migrate-cmd/models"

	"github.com/uptrace/bun"
)

func CreateChatbotCatalogItemTable(ctx context.Context, db *bun.DB) error {
	_, err := db.NewCreateTable().
		Model((*models.ChatbotCatalogItem)(nil)).
		IfNotExists().
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to create chatbot_catalog_items table: %w", err)
	}

	_, err = db.NewCreateIndex().
		Model((*models.ChatbotCatalogItem)(nil)).
		Index("idx_chatbot_catalog_items_active_type").
		Column("is_active", "item_type").
		IfNotExists().
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to create chatbot catalog index: %w", err)
	}

	return nil
}

func DropChatbotCatalogItemTable(ctx context.Context, db *bun.DB) error {
	_, err := db.NewDropTable().
		Model((*models.ChatbotCatalogItem)(nil)).
		IfExists().
		Cascade().
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("failed to drop chatbot_catalog_items table: %w", err)
	}

	return nil
}
