import apiClient from './apiClient'

const API_BASE_URL = process.env.REACT_APP_API_URL || 'http://localhost:8000'
const NORMALIZED_API_BASE_URL = API_BASE_URL.replace(/\/+$/, '')
const AUTH_PATH = NORMALIZED_API_BASE_URL.endsWith('/api/v1') ? '/auth' : '/api/v1/auth'

export const authService = {
  async changePassword(data) {
    const response = await apiClient.post(`${AUTH_PATH}/security/change-password`, data)
    return response.data
  },

  async getTwoFactorStatus() {
    const response = await apiClient.get(`${AUTH_PATH}/security/two-factor`)
    return response.data
  },

  async requestTwoFactorChange(enabled) {
    const response = await apiClient.post(`${AUTH_PATH}/security/two-factor/request`, { enabled })
    return response.data
  },

  async verifyTwoFactorChange(otp) {
    const response = await apiClient.post(`${AUTH_PATH}/security/two-factor/verify`, { otp })
    return response.data
  },
}

export default authService
