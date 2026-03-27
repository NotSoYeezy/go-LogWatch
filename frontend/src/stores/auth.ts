import { create } from 'zustand'
import { persist } from 'zustand/middleware'

export interface AuthUser {
  id: string
  email: string
  name: string
  role: string
}

export interface AuthStore {
  accessToken: string | null
  refreshToken: string | null
  user: AuthUser | null
  setTokens(access: string, refresh: string, user: AuthUser): void
  logout(): void
}

export const useAuthStore = create<AuthStore>()(
  persist(
    (set) => ({
      accessToken: null,
      refreshToken: null,
      user: null,

      setTokens(access, refresh, user) {
        set({ accessToken: access, refreshToken: refresh, user })
      },

      logout() {
        set({ accessToken: null, refreshToken: null, user: null })
      },
    }),
    {
      name: 'logwatch-auth',
      // Only persist tokens and user — do not persist derived state
      partialize: (state) => ({
        accessToken: state.accessToken,
        refreshToken: state.refreshToken,
        user: state.user,
      }),
    },
  ),
)
