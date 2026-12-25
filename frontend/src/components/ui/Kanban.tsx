import {
  apiErrorMessage,
  DeleteTaskApi,
  GetTasks,
  UpdateTaskStatusApi,
} from '@/api'
import { NotFound } from '@/pages'
import { TASK_STATUSES, type Task, type TaskStatus } from '@/types'
import { notifyError } from '@/utility'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useCallback, useState } from 'react'
import { useParams } from 'react-router-dom'
import EllipsisMenu, { type MenuItem } from './EllipsisMenu'
import { IssueLink } from './IssueLink'
import { TaskModal } from './TaskModal'

export const Kanban = () => {
  const { id } = useParams<{ id: string }>()

  if (!id) return <NotFound></NotFound>

  // The key drops the open task and the drag when the project changes.
  return <Board key={id} projectId={id} />
}

function Board({ projectId }: { projectId: string }) {
  const queryClient = useQueryClient()
  const queryKey = ['project-tasks', projectId]
  const [openTaskId, setOpenTaskId] = useState<string | null>(null)
  const [draggedTask, setDraggedTask] = useState<Task | null>(null)
  const closeTask = useCallback(() => setOpenTaskId(null), [])

  const {
    data: tasks,
    isLoading,
    isError,
  } = useQuery({
    queryKey,
    queryFn: ({ signal }) => GetTasks(projectId, signal),
  })

  const reload = () => queryClient.invalidateQueries({ queryKey })

  const showStatus = (taskId: string, status: TaskStatus) =>
    queryClient.setQueryData<Task[]>(queryKey, (current) =>
      current?.map((t) => (t.id === taskId ? { ...t, status } : t)),
    )

  const move = useMutation({
    mutationFn: ({ task, status }: { task: Task; status: TaskStatus }) =>
      UpdateTaskStatusApi(projectId, task.id, status),
    // The card changes column at once and goes back if the API refuses.
    onMutate: async ({ task, status }) => {
      await queryClient.cancelQueries({ queryKey })
      showStatus(task.id, status)
    },
    onError: (error, { task }) => {
      showStatus(task.id, task.status)
      notifyError(apiErrorMessage(error, 'Não foi possível mover a tarefa.'))
    },
    onSettled: reload,
  })

  const remove = useMutation({
    mutationFn: (task: Task) => DeleteTaskApi(projectId, task.id),
    onError: (error) =>
      notifyError(apiErrorMessage(error, 'Não foi possível excluir a tarefa.')),
    onSettled: reload,
  })

  if (isLoading)
    return (
      <div className='flex h-full items-center justify-center text-(--textMuted)'>
        <span>Carregando quadro...</span>
      </div>
    )

  if (isError)
    return (
      <div className='text-(--error)'>
        Erro ao carregar as tarefas do servidor.
      </div>
    )

  function moveTo(task: Task, status: TaskStatus) {
    if (task.status !== status) move.mutate({ task, status })
  }

  function confirmRemove(task: Task) {
    if (window.confirm(`Excluir a tarefa "${task.name}"?`)) remove.mutate(task)
  }

  const openTask = tasks?.find((t) => t.id === openTaskId)

  return (
    <div className='flex h-full gap-4 overflow-x-auto p-4'>
      {TASK_STATUSES.map((status) => (
        <Column
          key={status}
          status={status}
          tasks={tasks?.filter((t) => t.status === status) ?? []}
          canDrop={draggedTask !== null && draggedTask.status !== status}
          onDrop={() => {
            if (draggedTask) moveTo(draggedTask, status)
            setDraggedTask(null)
          }}
          renderTask={(task) => (
            <TaskCard
              key={task.id}
              task={task}
              onOpen={() => setOpenTaskId(task.id)}
              onMove={(to) => moveTo(task, to)}
              onDelete={() => confirmRemove(task)}
              onDragStart={() => setDraggedTask(task)}
              onDragEnd={() => setDraggedTask(null)}
            />
          )}
        />
      ))}
      {openTask && <TaskModal task={openTask} onClose={closeTask} />}
    </div>
  )
}

interface ColumnProps {
  status: TaskStatus
  tasks: Task[]
  canDrop: boolean
  onDrop: () => void
  renderTask: (task: Task) => React.ReactNode
}

function Column({ status, tasks, canDrop, onDrop, renderTask }: ColumnProps) {
  return (
    <section
      aria-label={status}
      onDragOver={(e) => {
        // Without this the browser refuses the drop.
        if (canDrop) e.preventDefault()
      }}
      onDrop={(e) => {
        e.preventDefault()
        onDrop()
      }}
      className={`flex h-max min-h-40 w-80 shrink-0 flex-col gap-3 rounded-lg border bg-(--fg) p-4 transition-colors ${
        canDrop ? 'border-dashed border-(--accent)' : 'border-transparent'
      }`}
    >
      <h2 className='flex justify-between text-sm font-bold text-(--textSecondary) uppercase'>
        {status}
        <span className='text-(--textMuted)'>{tasks.length}</span>
      </h2>
      {tasks.length === 0 && (
        <span className='text-sm text-(--textMuted)'>Nenhuma tarefa.</span>
      )}
      {tasks.map(renderTask)}
    </section>
  )
}

interface TaskCardProps {
  task: Task
  onOpen: () => void
  onMove: (status: TaskStatus) => void
  onDelete: () => void
  onDragStart: () => void
  onDragEnd: () => void
}

function TaskCard({
  task,
  onOpen,
  onMove,
  onDelete,
  onDragStart,
  onDragEnd,
}: TaskCardProps) {
  // The menu also moves tasks, for keyboards and touch screens.
  const actions: MenuItem[] = [
    { label: 'Editar', onClick: onOpen },
    ...TASK_STATUSES.filter((s) => s !== task.status).map((s) => ({
      label: `Mover para ${s}`,
      onClick: () => onMove(s),
    })),
    { label: 'Excluir', onClick: onDelete, variant: 'danger' },
  ]

  return (
    <div
      draggable
      onDragStart={(e) => {
        // Firefox starts a drag only when it carries data.
        e.dataTransfer.setData('text/plain', task.name)
        e.dataTransfer.effectAllowed = 'move'
        onDragStart()
      }}
      onDragEnd={onDragEnd}
      className='flex items-start justify-between gap-2 rounded-md border border-(--border) bg-(--bg) p-3 shadow-sm transition-colors hover:border-(--accent)'
    >
      <div className='flex min-w-0 flex-1 flex-col items-start gap-1'>
        <button
          type='button'
          onClick={onOpen}
          className='flex w-full cursor-pointer flex-col gap-1 text-left'
        >
          <span className='w-full text-sm font-semibold wrap-break-word text-(--textPrimary)'>
            {task.name}
          </span>
          {task.description && (
            <span className='line-clamp-2 w-full text-xs wrap-break-word text-(--textSecondary)'>
              {task.description}
            </span>
          )}
        </button>
        <IssueLink url={task.issue_url} />
      </div>

      <EllipsisMenu items={actions} />
    </div>
  )
}
