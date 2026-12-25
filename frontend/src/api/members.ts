import type {
  Membership,
  ProjectInvitation,
  ProjectMember,
  ProjectRole,
} from '@/types'
import { api } from './client'

/** Managers also get the invitations and requests that are still open. */
export async function GetProjectMembers(
  projectId: string,
  signal?: AbortSignal,
): Promise<ProjectMember[]> {
  const response = await api.get(`/projects/${projectId}/members`, { signal })
  return response.data
}

export async function GetMyProjectInvitations(
  signal?: AbortSignal,
): Promise<ProjectInvitation[]> {
  const response = await api.get('/myinvitations', { signal })
  return response.data
}

export async function GetMembership(
  projectId: string,
  signal?: AbortSignal,
): Promise<Membership> {
  const response = await api.get(`/projects/${projectId}/membership`, {
    signal,
  })
  return response.data
}

/** Accepts an invitation, enters a public project or asks to enter a private one. */
export async function JoinProject(projectId: string): Promise<void> {
  await api.post(`/projects/${projectId}/join`)
}

export async function LeaveProject(projectId: string): Promise<void> {
  await api.post(`/projects/${projectId}/leave`)
}

export async function DeclineProjectInvitation(
  projectId: string,
): Promise<void> {
  await api.delete(`/projects/${projectId}/invitation`)
}

export async function CancelJoinRequest(projectId: string): Promise<void> {
  await api.delete(`/projects/${projectId}/request`)
}

export async function InviteMember(
  projectId: string,
  username: string,
): Promise<void> {
  await api.post(`/projects/${projectId}/invitations`, { username })
}

export async function CancelProjectInvitation(
  projectId: string,
  userId: string,
): Promise<void> {
  await api.delete(`/projects/${projectId}/invitations/${userId}`)
}

export async function ApproveJoinRequest(
  projectId: string,
  userId: string,
): Promise<void> {
  await api.post(`/projects/${projectId}/requests/${userId}/approve`)
}

export async function RejectJoinRequest(
  projectId: string,
  userId: string,
): Promise<void> {
  await api.delete(`/projects/${projectId}/requests/${userId}`)
}

export async function UpdateMemberRole(
  projectId: string,
  userId: string,
  role: ProjectRole,
): Promise<void> {
  await api.put(`/projects/${projectId}/members/${userId}/role`, { role })
}

export async function RemoveMember(
  projectId: string,
  userId: string,
): Promise<void> {
  await api.delete(`/projects/${projectId}/members/${userId}`)
}
