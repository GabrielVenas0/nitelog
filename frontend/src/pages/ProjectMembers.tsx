import {
  ApproveJoinRequest,
  CancelProjectInvitation,
  GetProjectMembers,
  InviteMember,
  LeaveProject,
  RejectJoinRequest,
  RemoveMember,
  UpdateMemberRole,
} from '@/api'
import { Button, ConfirmButton, Input, Row, Section } from '@/components/ui'
import { useAuth, useMembershipChange, useProject } from '@/hooks'
import type { ProjectMember } from '@/types'
import { useQuery } from '@tanstack/react-query'
import { useParams } from 'react-router-dom'

const roleNames = { PROJECT_MANAGER: 'Gerente', MEMBER: 'Membro' }

export function ProjectMembers() {
  const { id } = useParams() as { id: string }
  const { data: project } = useProject(id)
  const { data, isLoading, isError } = useQuery({
    queryKey: ['project-members', id],
    queryFn: ({ signal }) => GetProjectMembers(id, signal),
  })

  const withStatus = (status: ProjectMember['status']) =>
    data?.filter((m) => m.status === status)
  const list = { projectId: id, isLoading, isError }

  return (
    <div className='flex max-w-3xl flex-col gap-10'>
      <h1 className='text-2xl font-semibold text-(--textPrimary)'>Membros</h1>
      {project?.can_manage && (
        <>
          <Requests {...list} members={withStatus('PENDING')} />
          <Invitations {...list} members={withStatus('INVITED')} />
        </>
      )}
      <Members
        {...list}
        members={withStatus('ACTIVE')}
        canManage={project?.can_manage ?? false}
      />
    </div>
  )
}

interface ListProps {
  projectId: string
  members: ProjectMember[] | undefined
  isLoading: boolean
  isError: boolean
}

function Requests({ projectId, members, ...state }: ListProps) {
  const change = useMembershipChange(projectId)

  return (
    <Section
      title='Pedidos para participar'
      {...state}
      error={change.error}
      emptyMessage={members?.length === 0 && 'Nenhum pedido aguardando.'}
    >
      {members?.map((m) => (
        <Row key={m.user_id} title={m.username} detail='Pediu para participar'>
          <ConfirmButton
            label='Recusar'
            confirmLabel='Confirmar recusa'
            disabled={change.isPending}
            onConfirm={() =>
              change.mutate(() => RejectJoinRequest(projectId, m.user_id))
            }
          />
          <Button
            disabled={change.isPending}
            onClick={() =>
              change.mutate(() => ApproveJoinRequest(projectId, m.user_id))
            }
          >
            Aprovar
          </Button>
        </Row>
      ))}
    </Section>
  )
}

function Invitations({ projectId, members, ...state }: ListProps) {
  const change = useMembershipChange(projectId)

  function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = e.currentTarget
    const username = String(new FormData(form).get('username'))
    change.mutate(() => InviteMember(projectId, username), {
      onSuccess: () => form.reset(),
    })
  }

  return (
    <Section
      title='Convites'
      {...state}
      error={change.error}
      emptyMessage={members?.length === 0 && 'Nenhum convite aberto.'}
      header={
        <form onSubmit={submit} className='flex items-end gap-3'>
          <Input
            name='username'
            label='Nome de usuário de quem você quer convidar'
            maxLength={100}
            autoComplete='off'
            required
          />
          <Button type='submit' disabled={change.isPending}>
            Convidar
          </Button>
        </form>
      }
    >
      {members?.map((m) => (
        <Row key={m.user_id} title={m.username} detail='Ainda não respondeu'>
          <ConfirmButton
            label='Cancelar convite'
            confirmLabel='Confirmar cancelamento'
            disabled={change.isPending}
            onConfirm={() =>
              change.mutate(() => CancelProjectInvitation(projectId, m.user_id))
            }
          />
        </Row>
      ))}
    </Section>
  )
}

function Members({
  projectId,
  members,
  canManage,
  ...state
}: ListProps & { canManage: boolean }) {
  const { user } = useAuth()
  const change = useMembershipChange(projectId)

  return (
    <Section
      title='Participantes'
      {...state}
      error={change.error}
      emptyMessage={members?.length === 0 && 'Ninguém participa deste projeto.'}
    >
      {members?.map((m) => {
        const isMe = m.user_id === user?.id
        const isManager = m.role === 'PROJECT_MANAGER'
        return (
          <Row
            key={m.user_id}
            title={isMe ? `${m.username} (você)` : m.username}
            detail={roleNames[m.role]}
          >
            {canManage && (
              <ConfirmButton
                key={m.role}
                label={isManager ? 'Tornar membro' : 'Tornar gerente'}
                confirmLabel='Confirmar mudança'
                disabled={change.isPending}
                onConfirm={() =>
                  change.mutate(() =>
                    UpdateMemberRole(
                      projectId,
                      m.user_id,
                      isManager ? 'MEMBER' : 'PROJECT_MANAGER',
                    ),
                  )
                }
              />
            )}
            {canManage && !isMe && (
              <ConfirmButton
                label='Remover'
                confirmLabel='Confirmar remoção'
                disabled={change.isPending}
                onConfirm={() =>
                  change.mutate(() => RemoveMember(projectId, m.user_id))
                }
              />
            )}
            {isMe && (
              <ConfirmButton
                label='Sair do projeto'
                confirmLabel='Confirmar saída'
                disabled={change.isPending}
                onConfirm={() => change.mutate(() => LeaveProject(projectId))}
              />
            )}
          </Row>
        )
      })}
    </Section>
  )
}
