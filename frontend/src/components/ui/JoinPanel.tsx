import {
  apiErrorMessage,
  CancelJoinRequest,
  DeclineProjectInvitation,
  GetMembership,
  JoinProject,
} from '@/api'
import { retryUnlessMissing, useAuth, useMembershipChange } from '@/hooks'
import type { Membership } from '@/types'
import { useQuery } from '@tanstack/react-query'
import { Button } from './Button'
import { ConfirmButton } from './ConfirmButton'

function describe({ status, visibility }: Membership, isAdmin: boolean) {
  if (status === 'ACTIVE')
    return { text: 'Não foi possível carregar o projeto. Tente de novo.' }
  if (status === 'INVITED')
    return {
      text: 'Você recebeu um convite para participar deste projeto.',
      join: 'Aceitar convite',
    }
  if (isAdmin)
    return { text: 'Você não participa deste projeto.', join: 'Entrar' }
  if (status === 'REMOVED')
    return {
      text: 'Você foi removido deste projeto e só pode voltar com um convite.',
    }
  if (visibility === 'PUBLIC')
    return {
      text: 'Este projeto é público e você ainda não participa dele.',
      join: 'Entrar no projeto',
    }
  if (status === 'PENDING')
    return { text: 'Seu pedido está aguardando a aprovação de um gerente.' }
  return {
    text: 'Este projeto é privado. Você pode pedir para participar, e um gerente decide.',
    join: 'Pedir para participar',
  }
}

/** Tells someone outside a project how they can get in, and lets them do it. */
export function JoinPanel({ projectId }: { projectId: string }) {
  const { user } = useAuth()
  const { data, isLoading, error } = useQuery({
    queryKey: ['membership', projectId],
    queryFn: ({ signal }) => GetMembership(projectId, signal),
    retry: retryUnlessMissing,
  })
  const change = useMembershipChange(projectId)

  if (isLoading) return <p className='text-(--textMuted)'>Carregando...</p>
  if (error || !data)
    return (
      <p role='alert' className='text-(--textPrimary)'>
        {apiErrorMessage(error, 'Não foi possível carregar o projeto.')}
      </p>
    )

  const { text, join } = describe(data, user?.global_role === 'NITE_ADMIN')

  return (
    <div className='flex flex-col gap-2 rounded-md border border-(--accent) p-3'>
      <div className='flex flex-wrap items-center justify-between gap-3'>
        <p className='text-(--textPrimary)'>
          {data.status === 'INVITED' && <strong>{data.project_name}: </strong>}
          {text}
        </p>
        <div className='flex items-center gap-2'>
          {data.status === 'INVITED' && (
            <ConfirmButton
              key='decline'
              label='Recusar'
              confirmLabel='Confirmar recusa'
              disabled={change.isPending}
              onConfirm={() =>
                change.mutate(() => DeclineProjectInvitation(projectId))
              }
            />
          )}
          {data.status === 'PENDING' && (
            <ConfirmButton
              key='cancel'
              label='Cancelar pedido'
              confirmLabel='Confirmar cancelamento'
              disabled={change.isPending}
              onConfirm={() =>
                change.mutate(() => CancelJoinRequest(projectId))
              }
            />
          )}
          {join && (
            <Button
              disabled={change.isPending}
              onClick={() => change.mutate(() => JoinProject(projectId))}
            >
              {join}
            </Button>
          )}
        </div>
      </div>
      {change.error && (
        <p role='alert' className='text-sm text-red-500'>
          {apiErrorMessage(
            change.error,
            'Não foi possível salvar a alteração.',
          )}
        </p>
      )}
    </div>
  )
}
