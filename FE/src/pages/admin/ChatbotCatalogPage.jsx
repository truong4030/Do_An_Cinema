import { useCallback, useEffect, useState } from 'react'
import { FaEdit, FaPlus, FaRobot, FaTrash } from 'react-icons/fa'
import AdminLayout from '../../components/admin/AdminLayout'
import { chatbotService } from '../../services/chatbotApi'

const emptyItem = () => ({
  item_type: 'combo',
  name: '',
  description: '',
  price: '0',
  is_active: true,
})

const formatPrice = (price) =>
  `${Number(price || 0).toLocaleString('vi-VN')} VNĐ`

export default function ChatbotCatalogPage() {
  const [items, setItems] = useState([])
  const [form, setForm] = useState(emptyItem)
  const [editingId, setEditingId] = useState(null)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [success, setSuccess] = useState('')

  const fetchItems = useCallback(async () => {
    try {
      setLoading(true)
      const response = await chatbotService.listCatalogItems()
      setItems(response.items || [])
      setError('')
    } catch (requestError) {
      setError(
        requestError.response?.data?.message ||
          'Không thể tải danh mục. Vui lòng đăng nhập lại bằng tài khoản quản lý.',
      )
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    fetchItems()
  }, [fetchItems])

  const resetForm = () => {
    setForm(emptyItem())
    setEditingId(null)
  }

  const handleSubmit = async (event) => {
    event.preventDefault()
    setSaving(true)
    setError('')
    setSuccess('')

    const item = { ...form, price: Number(form.price) }
    try {
      if (editingId) {
        await chatbotService.updateCatalogItem(editingId, item)
        setSuccess('Đã cập nhật mặt hàng. Chatbot sẽ dùng thông tin mới ngay.')
      } else {
        await chatbotService.createCatalogItem(item)
        setSuccess('Đã thêm mặt hàng. Chatbot sẽ dùng thông tin mới ngay.')
      }
      resetForm()
      await fetchItems()
    } catch (requestError) {
      setError(requestError.response?.data?.message || 'Không thể lưu mặt hàng')
    } finally {
      setSaving(false)
    }
  }

  const handleEdit = (item) => {
    setEditingId(item.id)
    setForm({
      item_type: item.item_type,
      name: item.name,
      description: item.description || '',
      price: String(item.price ?? 0),
      is_active: item.is_active,
    })
    setError('')
    setSuccess('')
  }

  const handleDelete = async (item) => {
    if (!window.confirm(`Bạn có chắc muốn xóa "${item.name}" khỏi danh mục chatbot?`)) {
      return
    }

    setError('')
    setSuccess('')
    try {
      await chatbotService.deleteCatalogItem(item.id)
      setSuccess('Đã xóa mặt hàng khỏi danh mục chatbot.')
      if (editingId === item.id) resetForm()
      await fetchItems()
    } catch (requestError) {
      setError(requestError.response?.data?.message || 'Không thể xóa mặt hàng')
    }
  }

  return (
    <AdminLayout>
      <div className="space-y-6">
        <div className="rounded-xl border border-gray-100 bg-white p-6 shadow-sm">
          <div className="flex items-center gap-4">
            <div className="flex h-12 w-12 items-center justify-center rounded-xl bg-purple-600 text-white">
              <FaRobot className="text-xl" />
            </div>
            <div>
              <h1 className="text-2xl font-bold text-gray-900">Combo và dịch vụ cho Chatbot</h1>
              <p className="text-gray-600">
                Thông tin đang hoạt động sẽ được chatbot đọc trực tiếp khi khách hỏi.
              </p>
            </div>
          </div>
        </div>

        {error && (
          <div role="alert" className="rounded-lg border border-red-200 bg-red-50 p-4 text-red-700">
            {error}
          </div>
        )}
        {success && (
          <div role="status" className="rounded-lg border border-green-200 bg-green-50 p-4 text-green-700">
            {success}
          </div>
        )}

        <form onSubmit={handleSubmit} className="space-y-4 rounded-xl bg-white p-6 shadow-sm">
          <h2 className="text-lg font-semibold text-gray-900">
            {editingId ? 'Chỉnh sửa mặt hàng' : 'Thêm combo hoặc dịch vụ'}
          </h2>
          <div className="grid gap-4 md:grid-cols-2">
            <div>
              <label htmlFor="item_type" className="mb-1 block text-sm font-medium text-gray-700">
                Loại
              </label>
              <select
                id="item_type"
                value={form.item_type}
                onChange={(event) => setForm({ ...form, item_type: event.target.value })}
                className="w-full rounded-lg border border-gray-300 px-3 py-2"
              >
                <option value="combo">Combo bắp nước</option>
                <option value="service">Dịch vụ tại rạp</option>
              </select>
            </div>
            <div>
              <label htmlFor="catalog_name" className="mb-1 block text-sm font-medium text-gray-700">
                Tên
              </label>
              <input
                id="catalog_name"
                required
                maxLength={120}
                value={form.name}
                onChange={(event) => setForm({ ...form, name: event.target.value })}
                className="w-full rounded-lg border border-gray-300 px-3 py-2"
              />
            </div>
            <div>
              <label htmlFor="catalog_price" className="mb-1 block text-sm font-medium text-gray-700">
                Giá (VNĐ; dịch vụ miễn phí nhập 0)
              </label>
              <input
                id="catalog_price"
                type="number"
                min="0"
                max="1000000000"
                step="1000"
                required
                value={form.price}
                onChange={(event) => setForm({ ...form, price: event.target.value })}
                className="w-full rounded-lg border border-gray-300 px-3 py-2"
              />
            </div>
            <label className="flex items-center gap-2 self-end pb-2 text-sm text-gray-700">
              <input
                type="checkbox"
                checked={form.is_active}
                onChange={(event) => setForm({ ...form, is_active: event.target.checked })}
              />
              Đang cung cấp / hiển thị cho chatbot
            </label>
          </div>
          <div>
            <label htmlFor="catalog_description" className="mb-1 block text-sm font-medium text-gray-700">
              Mô tả
            </label>
            <textarea
              id="catalog_description"
              maxLength={1000}
              rows={3}
              value={form.description}
              onChange={(event) => setForm({ ...form, description: event.target.value })}
              className="w-full rounded-lg border border-gray-300 px-3 py-2"
              placeholder="Ví dụ: gồm 1 bắp lớn và 2 nước ngọt"
            />
          </div>
          <div className="flex gap-3">
            <button
              type="submit"
              disabled={saving}
              className="inline-flex items-center gap-2 rounded-lg bg-purple-600 px-4 py-2 font-semibold text-white hover:bg-purple-700 disabled:opacity-50"
            >
              <FaPlus />
              {saving ? 'Đang lưu...' : editingId ? 'Lưu thay đổi' : 'Thêm vào danh mục'}
            </button>
            {editingId && (
              <button
                type="button"
                onClick={resetForm}
                className="rounded-lg bg-gray-200 px-4 py-2 font-semibold text-gray-700 hover:bg-gray-300"
              >
                Hủy sửa
              </button>
            )}
          </div>
        </form>

        <section className="overflow-hidden rounded-xl bg-white shadow-sm">
          <div className="border-b border-gray-100 p-6">
            <h2 className="text-lg font-semibold text-gray-900">Danh mục ({items.length})</h2>
          </div>
          {loading ? (
            <p className="p-6 text-gray-500">Đang tải danh mục...</p>
          ) : items.length === 0 ? (
            <p className="p-6 text-gray-500">Chưa có combo hoặc dịch vụ nào.</p>
          ) : (
            <div className="overflow-x-auto">
              <table className="min-w-full divide-y divide-gray-200">
                <thead className="bg-gray-50">
                  <tr>
                    <th className="px-5 py-3 text-left text-xs font-semibold uppercase text-gray-500">Loại / tên</th>
                    <th className="px-5 py-3 text-left text-xs font-semibold uppercase text-gray-500">Mô tả</th>
                    <th className="px-5 py-3 text-left text-xs font-semibold uppercase text-gray-500">Giá</th>
                    <th className="px-5 py-3 text-left text-xs font-semibold uppercase text-gray-500">Trạng thái</th>
                    <th className="px-5 py-3 text-right text-xs font-semibold uppercase text-gray-500">Thao tác</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-gray-100">
                  {items.map((item) => (
                    <tr key={item.id}>
                      <td className="px-5 py-4">
                        <p className="text-xs text-gray-500">
                          {item.item_type === 'combo' ? 'Combo bắp nước' : 'Dịch vụ tại rạp'}
                        </p>
                        <p className="font-medium text-gray-900">{item.name}</p>
                      </td>
                      <td className="max-w-md px-5 py-4 text-sm text-gray-600">{item.description || '—'}</td>
                      <td className="whitespace-nowrap px-5 py-4 text-sm font-semibold text-gray-900">
                        {formatPrice(item.price)}
                      </td>
                      <td className="px-5 py-4 text-sm">
                        <span className={item.is_active ? 'text-green-700' : 'text-gray-500'}>
                          {item.is_active ? 'Đang hoạt động' : 'Đã ẩn'}
                        </span>
                      </td>
                      <td className="whitespace-nowrap px-5 py-4 text-right">
                        <button
                          type="button"
                          aria-label={`Sửa ${item.name}`}
                          onClick={() => handleEdit(item)}
                          className="mr-3 text-blue-600 hover:text-blue-800"
                        >
                          <FaEdit />
                        </button>
                        <button
                          type="button"
                          aria-label={`Xóa ${item.name}`}
                          onClick={() => handleDelete(item)}
                          className="text-red-600 hover:text-red-800"
                        >
                          <FaTrash />
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      </div>
    </AdminLayout>
  )
}
