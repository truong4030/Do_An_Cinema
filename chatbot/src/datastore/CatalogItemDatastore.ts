import type { Pool } from 'pg'
import type { ActiveCatalogItem, CatalogItem, CatalogItemInput } from '../types/catalogItem.js'

export class CatalogItemDatastore {
    constructor(private pool: Pool) {}

    async listItems(): Promise<CatalogItem[]> {
        const result = await this.pool.query<CatalogItem>(`
            SELECT id, item_type, name, description, price::double precision AS price,
                   is_active, created_at, updated_at
            FROM chatbot_catalog_items
            WHERE item_type = 'service'
            ORDER BY item_type ASC, name ASC
        `)
        return result.rows
    }

    async getActiveItems(branchId?: string): Promise<ActiveCatalogItem[]> {
        const result = await this.pool.query<ActiveCatalogItem>(`
            SELECT item_type, name, description, price::double precision AS price
            FROM chatbot_catalog_items
            WHERE is_active = TRUE AND item_type = 'service'
            UNION ALL
            SELECT 'combo' AS item_type, i.name, coalesce(i.description,'') AS description, i.price::float8 AS price
            FROM cinema_concession_inventory i JOIN cinema_branches b ON b.id=i.branch_id
            WHERE b.id=$1 AND b.status='ACTIVE' AND i.active AND i.stock>0
            ORDER BY item_type ASC, name ASC
            LIMIT 40
        `, [branchId])
        return result.rows
    }

    async createItem(item: CatalogItemInput): Promise<CatalogItem> {
        const result = await this.pool.query<CatalogItem>(
            `
                INSERT INTO chatbot_catalog_items
                    (item_type, name, description, price, is_active)
                VALUES ($1, $2, $3, $4, $5)
                RETURNING id, item_type, name, description, price::double precision AS price,
                          is_active, created_at, updated_at
            `,
            [item.item_type, item.name, item.description, item.price, item.is_active],
        )
        return result.rows[0]
    }

    async updateItem(id: string, item: CatalogItemInput): Promise<CatalogItem | null> {
        const result = await this.pool.query<CatalogItem>(
            `
                UPDATE chatbot_catalog_items
                SET item_type = $2,
                    name = $3,
                    description = $4,
                    price = $5,
                    is_active = $6,
                    updated_at = NOW()
                WHERE id = $1 AND item_type = 'service'
                RETURNING id, item_type, name, description, price::double precision AS price,
                          is_active, created_at, updated_at
            `,
            [id, item.item_type, item.name, item.description, item.price, item.is_active],
        )
        return result.rows[0] || null
    }

    async deleteItem(id: string): Promise<boolean> {
        const result = await this.pool.query(
            'DELETE FROM chatbot_catalog_items WHERE id = $1 AND item_type = $2',
            [id, 'service'],
        )
        return (result.rowCount || 0) > 0
    }
}
