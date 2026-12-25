import { createContext } from 'react'
import type { User } from './types'

interface AuthContextType {
  user: User | undefined
  setUser: React.Dispatch<React.SetStateAction<User | undefined>>
  isLoading: boolean | undefined
  logout: () => Promise<void>
}

export const AuthContext = createContext<AuthContextType | undefined>(undefined)
