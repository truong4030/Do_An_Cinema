import { CatalogService, CatalogValidationError } from './CatalogService'

describe('CatalogService.createInput', () => {
    it('trims text fields and accepts a valid active combo', () => {
        expect(
            CatalogService.createInput({
                item_type: 'combo',
                name: '  Combo đôi  ',
                description: '  Một bắp và hai nước  ',
                price: 120000,
                is_active: true,
            }),
        ).toEqual({
            item_type: 'combo',
            name: 'Combo đôi',
            description: 'Một bắp và hai nước',
            price: 120000,
            is_active: true,
        })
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
            item_type: 'combo',
            name: 'Mặt hàng',
            description: '',
            price: Number.NaN,
            is_active: true,
        },
    ])('rejects invalid catalog values: %o', (input) => {
        expect(() => CatalogService.createInput(input)).toThrow(CatalogValidationError)
    })
})
