import type {
  ExploreProject,
  Project,
  ProjectDetails,
  Visibility,
} from '@/types'
import { api } from './client'

export async function GetExploreProjects(
  signal?: AbortSignal,
): Promise<ExploreProject[]> {
  const response = await api.get('/explore', { signal })
  return response.data
}

export async function GetMyProjects(signal?: AbortSignal): Promise<Project[]> {
  const response = await api.get('/myprojects', { signal })
  return response.data
}

export async function GetProjectById(
  project_id: string,
): Promise<ProjectDetails> {
  const response = await api.get(`/projects/${project_id}`)
  return response.data
}

export async function CreateProjectApi(
  name: string,
  githubRepo: string | null,
  visibility: Visibility,
): Promise<Project> {
  const response = await api.post<Project>('/projects', {
    name,
    github_repo: githubRepo,
    visibility,
  })
  return response.data
}

export async function UpdateProjectVisibility(
  projectId: string,
  visibility: Visibility,
): Promise<Project> {
  const response = await api.put(`/projects/${projectId}/visibility`, {
    visibility,
  })
  return response.data
}
