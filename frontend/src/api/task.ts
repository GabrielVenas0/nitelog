import type { Task, TaskStatus } from '@/types'
import { api } from './client'

export async function GetTasks(
  projectId: string,
  signal?: AbortSignal,
): Promise<Task[]> {
  const response = await api.get(`/projects/${projectId}/tasks`, { signal })
  // The API sends null for a project without tasks.
  return response.data ?? []
}

export async function CreateTaskApi(
  projectId: string,
  name: string,
  description: string,
): Promise<Task> {
  const response = await api.post<Task>(`/projects/${projectId}/tasks`, {
    name,
    description,
  })
  return response.data
}

export async function UpdateTaskApi(
  projectId: string,
  taskId: string,
  name: string,
  description: string,
): Promise<Task> {
  const response = await api.put<Task>(
    `/projects/${projectId}/tasks/${taskId}`,
    { name, description },
  )
  return response.data
}

export async function UpdateTaskStatusApi(
  projectId: string,
  taskId: string,
  status: TaskStatus,
): Promise<Task> {
  const response = await api.put<Task>(
    `/projects/${projectId}/tasks/${taskId}/status`,
    { status },
  )
  return response.data
}

export async function DeleteTaskApi(
  projectId: string,
  taskID: string,
): Promise<void> {
  await api.delete(`/projects/${projectId}/tasks/${taskID}`)
}

export async function GetCompletedTasks(signal?: AbortSignal): Promise<Task> {
  const response = await api.get('/completedtasks', { signal })
  return response.data
}

export async function GetMyTasks(signal?: AbortSignal): Promise<Task> {
  const response = await api.get('/mytasks', { signal })
  return response.data
}

export async function GetFavoriteTasks(signal?: AbortSignal): Promise<Task> {
  const response = await api.post<Task>('/favtasks', { signal })
  return response.data
}
