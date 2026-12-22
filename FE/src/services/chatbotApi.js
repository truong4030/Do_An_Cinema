import apiClient from './apiClient'

export const chatbotService = {
  sendMessage: async (message, conversationId = null, context = {}) => {
    try {
      const response = await apiClient.post('/chatbot/message', {
        message,
        conversation_id: conversationId,
        branch_id: context.branchId || undefined,
        showtime_id: context.showtimeId || undefined,
        booking_id: window.location.pathname.match(/^\/booking\/([^/]+)\/(checkout|payment)$/)?.[1],
      }, {
        signal: context.signal,
        timeout: 180000,
      })
      return response.data
    } catch (error) {
      if (context.signal?.aborted) return null
      return {
        success: false,
        message: error.response?.data?.message || 'Có lỗi xảy ra khi gửi tin nhắn',
      }
    }
  },

  uploadDocument: async (file, title) => {
    try {
      const formData = new FormData()
      formData.append('document', file)
      if (title) {
        formData.append('title', title)
      }

      const response = await apiClient.post('/chatbot/document/upload', formData, {
        headers: {
          'Content-Type': 'multipart/form-data',
        },
      })
      return response.data
    } catch (error) {
      console.error('Error uploading document:', error)
      throw error
    }
  },

  listDocuments: async (limit = 10, offset = 0) => {
    try {
      const response = await apiClient.get('/chatbot/document/list', {
        params: { limit, offset },
      })
      return response.data
    } catch (error) {
      console.error('Error listing documents:', error)
      throw error
    }
  },

  getDocument: async (id) => {
    try {
      const response = await apiClient.get(`/chatbot/document/${id}`)
      return response.data
    } catch (error) {
      console.error('Error getting document:', error)
      throw error
    }
  },

  deleteDocument: async (id) => {
    try {
      const response = await apiClient.delete(`/chatbot/document/${id}`)
      return response.data
    } catch (error) {
      console.error('Error deleting document:', error)
      throw error
    }
  },

  getDocumentChunks: async (id) => {
    try {
      const response = await apiClient.get(`/chatbot/document/${id}/chunks`)
      return response.data
    } catch (error) {
      console.error('Error getting document chunks:', error)
      throw error
    }
  },

  listCatalogItems: async () => {
    const response = await apiClient.get('/chatbot/catalog')
    return response.data
  },

  createCatalogItem: async (item) => {
    const response = await apiClient.post('/chatbot/catalog', item)
    return response.data
  },

  updateCatalogItem: async (id, item) => {
    const response = await apiClient.put(`/chatbot/catalog/${id}`, item)
    return response.data
  },

  deleteCatalogItem: async (id) => {
    const response = await apiClient.delete(`/chatbot/catalog/${id}`)
    return response.data
  },
}
