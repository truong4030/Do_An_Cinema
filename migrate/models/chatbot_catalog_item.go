package models

import (
	"time"

	"github.com/uptrace/bun"
)

type ChatbotCatalogItem struct {
	bun.BaseModel `bun:"table:chatbot_catalog_items,alias:cci"`

	ID          string    `bun:"id,pk,type:uuid,default:gen_random_uuid()"`
	ItemType    string    `bun:"item_type,notnull"`
	Name        string    `bun:"name,notnull"`
	Description string    `bun:"description,notnull,type:text"`
	Price       float64   `bun:"price,notnull,type:decimal(12,2),default:0"`
	IsActive    bool      `bun:"is_active,notnull,default:true"`
	CreatedAt   time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
	UpdatedAt   time.Time `bun:"updated_at,nullzero,notnull,default:current_timestamp"`
}
