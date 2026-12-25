export interface Project {
  id: string
  name: string
  github_repo?: string | null
  created_at: string
  updated_at: string
}

export interface Task {
  id: string
  name: string
  project_id: string
  creator_id: string | null
  status: string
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
