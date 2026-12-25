export interface Project {
  id: string
  name: string
  github_repo?: string | null
  created_at: string
  updated_at: string
}

/** The columns of the board, in order. The API accepts only these values. */
export const TASK_STATUSES = [
  'Não iniciado',
  'Em andamento',
  'Concluído',
] as const

export type TaskStatus = (typeof TASK_STATUSES)[number]

export interface Task {
  id: string
  name: string
  description: string
  project_id: string
  creator_id: string | null
  status: TaskStatus
  label: string | null
  issue_url: string | null
  created_at: string
  updated_at: string
}

export interface User {
  id: string
  username: string
  email: string
  global_role: string
}

export interface PendingRegistration {
  id: string
  username: string
  email: string
  created_at: string
}

export interface Invitation {
  id: string
  email: string
  expires_at: string
}

/** The token is only available when the invitation is created. */
export interface NewInvitation extends Invitation {
  token: string
}

export interface Account {
  id: string
  username: string
  email: string
  global_role: 'MEMBER' | 'NITE_ADMIN'
  deactivated: boolean
}
