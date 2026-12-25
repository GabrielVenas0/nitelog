import { GetMeApi, LogoutApi, setSessionEndedHandler } from '@/api'
import { type User, AuthContext } from '@/types'
import { useQueryClient } from '@tanstack/react-query'
import React, { useCallback, useEffect, useState } from 'react'

export const AuthProvider = ({ children }: { children: React.ReactNode }) => {
  const [user, setUser] = useState<User | undefined>(undefined)
  const [isLoading, setIsLoading] = useState(true)
  const queryClient = useQueryClient()

  // Without a user, ProtectedRoute goes to the login page. The cache is cleared
  // so that the next person to log in does not see this one's data.
  const endSession = useCallback(() => {
    setUser(undefined)
    queryClient.clear()
  }, [queryClient])

  useEffect(() => {
    if (!user) return
    setSessionEndedHandler(endSession)
    return () => setSessionEndedHandler(null)
  }, [user, endSession])

  const logout = useCallback(async () => {
    await LogoutApi()
    endSession()
  }, [endSession])

  useEffect(() => {
    const checkUser = async () => {
      try {
        const result = await GetMeApi()
        setUser(result)
      } catch (err) {
        console.log(err)
        setUser(undefined)
      } finally {
        setIsLoading(false)
      }
    }
    checkUser()
  }, [])

  return (
    <AuthContext.Provider value={{ user, setUser, isLoading, logout }}>
      {children}
    </AuthContext.Provider>
  )
}
