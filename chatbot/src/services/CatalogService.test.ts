import { CatalogService, CatalogValidationError } from './CatalogService'

describe('CatalogService.createInput', () => {
    it('trims text fields and accepts a valid active service', () => {
        expect(
            CatalogService.createInput({
                item_type: 'service',
                name: '  Gửi xe  ',
                description: '  Dịch vụ gửi xe  ',
                price: 120000,
                is_active: true,
            }),
        ).toEqual({
            item_type: 'service',
            name: 'Gửi xe',
            description: 'Dịch vụ gửi xe',
            price: 120000,
            is_active: true,
        })
    })

    it('keeps food pricing exclusively in the branch inventory', () => {
        expect(() => CatalogService.createInput({
            item_type: 'combo', name: 'Combo đôi', description: '', price: 120000, is_active: true,
        })).toThrow(CatalogValidationError)
    })

    it.each([
        {
            item_type: 'unknown',
            name: 'Mặt hàng',
            description: '',
            price: 10000,
            is_active: true,
        },
        {
            item_type: 'service',
            name: 'Mặt hàng',
            description: '',
            price: -1,
            is_active: true,
        },
        {
            item_type: 'service',
            name: 'Mặt hàng',
            description: '',
            price: Number.NaN,
            is_active: true,
        },
    ])('rejects invalid catalog values: %o', (input) => {
        expect(() => CatalogService.createInput(input)).toThrow(CatalogValidationError)
    })
})
