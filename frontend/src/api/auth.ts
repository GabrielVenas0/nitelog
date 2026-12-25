import { isAxiosError } from 'axios'
import type { User } from '@/types'
import { api } from './client'

interface RegisterApiProps {
  username: FormDataEntryValue | null
  password: FormDataEntryValue | null
  email: FormDataEntryValue | null
  invitationToken: string | null
}

interface LoginApiProps {
  username: FormDataEntryValue | null
  password: FormDataEntryValue | null
}

export async function GetMeApi() {
  const response = await api.get('/auth/me', {})
  return response.data
}

/**
 * Returns the new user when an invitation let them in, or null when the account
 * has to wait for approval.
 */
export async function RegisterApi({
  username: u,
  password: p,
  email: e,
  invitationToken,
}: RegisterApiProps): Promise<User | null> {
  const response = await api.post('/auth/register', {
    username: u,
    password: p,
    email: e,
    invitation_token: invitationToken ?? '',
  })
  return response.status === 201 ? response.data : null
}

/** The email the invitation is for, or null when the link no longer works. */
export async function GetInvitationEmail(
  token: string,
  signal?: AbortSignal,
): Promise<string | null> {
  try {
    const response = await api.get<{ email: string }>(
      `/auth/invitations/${encodeURIComponent(token)}`,
      { signal },
    )
    return response.data.email
  } catch (error) {
    if (isAxiosError(error) && error.response?.status === 404) return null
    throw error
  }
}

export async function LoginApi({ username: u, password: p }: LoginApiProps) {
  const response = await api.post('/auth/login', {
    username: u,
    password: p,
  })
  return response.data
}

export async function LogoutApi(): Promise<void> {
  await api.post('/auth/logout')
}
