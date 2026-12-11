export type CatalogItemType = 'combo' | 'service'

export interface CatalogItem {
    id: string
    item_type: CatalogItemType
    name: string
    description: string
    price: number
    is_active: boolean
    created_at: Date
    updated_at: Date
}

export interface CatalogItemInput {
    item_type: CatalogItemType
    name: string
    description: string
    price: number
    is_active: boolean
}

export type ActiveCatalogItem = Pick<CatalogItem, 'item_type' | 'name' | 'description' | 'price'>
