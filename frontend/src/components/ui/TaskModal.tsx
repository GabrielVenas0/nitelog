import { apiErrorMessage, UpdateTaskApi } from '@/api'
import type { Task } from '@/types'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useEffect } from 'react'
import { Button } from './Button'
import { CloseButton } from './CloseButton'
import { Input } from './Input'
import { Textarea } from './Textarea'

interface TaskModalProps {
  task: Task
  onClose: () => void
}

/** Shows a task and edits its name and description. */
export function TaskModal({ task, onClose }: TaskModalProps) {
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: (fields: { name: string; description: string }) =>
      UpdateTaskApi(task.project_id, task.id, fields.name, fields.description),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ['project-tasks', task.project_id],
      })
      onClose()
    },
  })

  useEffect(() => {
    const handleKeydown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    document.addEventListener('keydown', handleKeydown)
    return () => document.removeEventListener('keydown', handleKeydown)
  }, [onClose])

  function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const formData = new FormData(e.currentTarget)
    save.mutate({
      name: String(formData.get('name')),
      description: String(formData.get('description')),
    })
  }

  return (
    <div
      className='fixed inset-0 z-50 flex h-screen items-center justify-center bg-black/40 backdrop-blur-sm'
      // Not onClick: selecting text and releasing outside would close the modal.
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose()
      }}
    >
      <div
        role='dialog'
        aria-modal='true'
        aria-labelledby='task-modal-title'
        className='flex w-full max-w-lg flex-col gap-4 rounded-xl border border-(--border) bg-(--bg) p-6 shadow-2xl'
      >
        <div className='flex items-center justify-between border-b border-(--border) pb-4'>
          <div>
            <h1
              id='task-modal-title'
              className='text-lg font-bold text-(--textPrimary)'
            >
              Editar tarefa
            </h1>
            <p className='text-sm text-(--textSecondary)'>{task.status}</p>
          </div>
          <CloseButton onClick={onClose} />
        </div>

        <form onSubmit={submit} className='flex flex-col gap-5'>
          <Input
            name='name'
            label='Título da Tarefa'
            defaultValue={task.name}
            minLength={3}
            maxLength={100}
            autoFocus
            required
          />
          <Textarea
            name='description'
            label='Descrição'
            defaultValue={task.description}
            maxLength={5000}
            rows={8}
          />
          {save.isError && (
            <p role='alert' className='text-sm text-(--error)'>
              {apiErrorMessage(
                save.error,
                'Não foi possível salvar a tarefa. Tente de novo.',
              )}
            </p>
          )}
          <div className='flex justify-end gap-3'>
            <Button type='button' onClick={onClose}>
              Cancelar
            </Button>
            <Button type='submit' disabled={save.isPending}>
              Salvar
            </Button>
          </div>
        </form>
      </div>
    </div>
  )
}
