export type Visibility = 'PUBLIC' | 'PRIVATE'
export type ProjectRole = 'PROJECT_MANAGER' | 'MEMBER'
export type MembershipStatus =
  | 'INVITED'
  | 'PENDING'
  | 'ACTIVE'
  | 'LEFT'
  | 'REMOVED'

export interface Project {
  id: string
  name: string
  visibility: Visibility
  github_repo?: string | null
  created_at: string
  updated_at: string
}

/** A project with what the logged-in person may do in it. */
export interface ProjectDetails extends Project {
  /** Empty when the person does not take part in the project. */
  project_role: ProjectRole | ''
  can_edit_tasks: boolean
  can_manage: boolean
}

export interface ExploreProject {
  id: string
  name: string
  visibility: Visibility
  created_at: string
  /** Empty when the person never took part in the project. */
  membership_status: MembershipStatus | ''
}

export interface ProjectInvitation {
  id: string
  name: string
  visibility: Visibility
}

export interface Membership {
  /** Empty when the person may not see the project. */
  project_name: string
  visibility: Visibility
  status: MembershipStatus | ''
}

export interface ProjectMember {
  user_id: string
  username: string
  role: ProjectRole
  status: 'ACTIVE' | 'INVITED' | 'PENDING'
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
