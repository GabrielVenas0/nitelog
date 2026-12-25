import { apiErrorMessage, UpdateProjectVisibility } from '@/api'
import { Button, VisibilitySelect } from '@/components/ui'
import { useProject } from '@/hooks'
import type { Visibility } from '@/types'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useParams } from 'react-router-dom'

export function ProjectSettings() {
  const { id } = useParams() as { id: string }
  const { data: project } = useProject(id)

  if (!project) return null
  // The API refuses the change too. This only avoids a form that cannot be saved.
  if (!project.can_manage)
    return (
      <p className='text-(--textPrimary)'>
        Apenas gerentes do projeto podem ver as configurações.
      </p>
    )

  return (
    <div className='flex max-w-3xl flex-col gap-10'>
      <h1 className='text-2xl font-semibold text-(--textPrimary)'>
        Configurações do projeto
      </h1>
      <VisibilityForm projectId={id} visibility={project.visibility} />
    </div>
  )
}

function VisibilityForm({
  projectId,
  visibility,
}: {
  projectId: string
  visibility: Visibility
}) {
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: (value: Visibility) =>
      UpdateProjectVisibility(projectId, value),
    onSuccess: () =>
      Promise.all(
        [
          ['project', projectId],
          ['membership', projectId],
          ['my-projects'],
          ['explore-projects'],
        ].map((queryKey) => queryClient.invalidateQueries({ queryKey })),
      ),
  })

  function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault()
    save.mutate(new FormData(e.currentTarget).get('visibility') as Visibility)
  }

  return (
    <form
      onSubmit={submit}
      onChange={() => save.reset()}
      className='flex flex-col items-start gap-4'
    >
      <VisibilitySelect defaultValue={visibility} />
      {save.error && (
        <p role='alert' className='text-sm text-red-500'>
          {apiErrorMessage(save.error, 'Não foi possível salvar a alteração.')}
        </p>
      )}
      <div className='flex items-center gap-3'>
        <Button type='submit' disabled={save.isPending}>
          Salvar
        </Button>
        {save.isSuccess && (
          <p role='status' className='text-sm text-(--textSecondary)'>
            Alteração salva.
          </p>
        )}
      </div>
    </form>
  )
}
