import { defineStore } from 'pinia'
import { ref } from 'vue'
import { fetchJson } from '../api/client'
import { useDeviceStore } from './devices'

export interface User {
  id: number
  username: string
  role: string
  isApproved: boolean
  pfp: number
  lan?: boolean
}

export const useAuthStore = defineStore('auth', () => {
  const user = ref<User | null>(null)
  const isAuthenticated = ref(false)
  const isInitializing = ref(true)

  async function checkAuth() {
    try {
      const userData = await fetchJson<User>('/api/auth/me')
      user.value = userData
      isAuthenticated.value = true
    } catch (error) {
      user.value = null
      isAuthenticated.value = false
    } finally {
      isInitializing.value = false
    }
  }

  async function login(username: string, password: string) {
    await fetchJson('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    })
    await checkAuth()
  }

  async function register(username: string, password: string) {
    await fetchJson('/api/auth/register', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    })
  }

  async function changePassword(currentPassword: string, newPassword: string) {
    await fetchJson('/api/auth/password', {
      method: 'PUT',
      body: JSON.stringify({ currentPassword, newPassword }),
    })
  }

  async function updatePFP(pfp: number) {
    await fetchJson('/api/auth/pfp', {
      method: 'PUT',
      body: JSON.stringify({ pfp }),
    })
    if (user.value) {
      user.value.pfp = pfp
    }
  }

  async function logout() {
    await fetchJson('/api/auth/logout', { method: 'POST' })
    user.value = null
    isAuthenticated.value = false
    useDeviceStore().reset()
  }

  return {
    user,
    isAuthenticated,
    isInitializing,
    checkAuth,
    login,
    register,
    changePassword,
    updatePFP,
    logout,
  }
})
