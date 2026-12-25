import type {
  Account,
  Invitation,
  NewInvitation,
  PendingRegistration,
} from '@/types'
import { api } from './client'

export async function GetRegistrations(
  signal?: AbortSignal,
): Promise<PendingRegistration[]> {
  const response = await api.get('/admin/registrations', { signal })
  return response.data
}

export async function ApproveRegistration(id: string): Promise<void> {
  await api.post(`/admin/registrations/${id}/approve`)
}

export async function RejectRegistration(id: string): Promise<void> {
  await api.delete(`/admin/registrations/${id}`)
}

export async function GetInvitations(
  signal?: AbortSignal,
): Promise<Invitation[]> {
  const response = await api.get('/admin/invitations', { signal })
  return response.data
}

export async function CreateInvitation(email: string): Promise<NewInvitation> {
  const response = await api.post('/admin/invitations', { email })
  return response.data
}

export async function RevokeInvitation(id: string): Promise<void> {
  await api.delete(`/admin/invitations/${id}`)
}

export async function GetAccounts(signal?: AbortSignal): Promise<Account[]> {
  const response = await api.get('/admin/users', { signal })
  return response.data
}

export async function DeactivateAccount(id: string): Promise<void> {
  await api.post(`/admin/users/${id}/deactivate`)
}

export async function ReactivateAccount(id: string): Promise<void> {
  await api.post(`/admin/users/${id}/reactivate`)
}

export async function UpdateGlobalRole(
  id: string,
  globalRole: Account['global_role'],
): Promise<void> {
  await api.put(`/admin/users/${id}/role`, { global_role: globalRole })
}
