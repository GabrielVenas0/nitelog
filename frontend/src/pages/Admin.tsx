import {
  apiErrorMessage,
  ApproveRegistration,
  CreateInvitation,
  DeactivateAccount,
  GetAccounts,
  GetInvitations,
  GetRegistrations,
  ReactivateAccount,
  RejectRegistration,
  RevokeInvitation,
  UpdateGlobalRole,
} from '@/api'
import { Button, Input } from '@/components/ui'
import { useAuth } from '@/hooks'
import type { Account, NewInvitation } from '@/types'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { Navigate } from 'react-router-dom'

const formatDate = (date: string) => new Date(date).toLocaleDateString('pt-BR')

export function Admin() {
  const { user } = useAuth()

  // The API refuses these requests too. This only avoids a page of errors.
  if (user?.global_role !== 'NITE_ADMIN')
    return <Navigate to='/foryou' replace />

  return (
    <div className='flex max-w-3xl flex-col gap-10'>
      <h1 className='text-2xl font-semibold text-(--textPrimary)'>
        Administração
      </h1>
      <Registrations />
      <Invitations />
      <Accounts currentUserId={user.id} />
    </div>
  )
}

function Registrations() {
  const queryClient = useQueryClient()
  const { data, isLoading, isError } = useQuery({
    queryKey: ['admin-registrations'],
    queryFn: ({ signal }) => GetRegistrations(signal),
  })
  // Reload after an error too: another admin may have handled the same account.
  const onSettled = () =>
    queryClient.invalidateQueries({ queryKey: ['admin-registrations'] })
  const approve = useMutation({
    mutationFn: ApproveRegistration,
    onSettled: () => {
      // An approved registration becomes an account.
      queryClient.invalidateQueries({ queryKey: ['admin-accounts'] })
      return onSettled()
    },
  })
  const reject = useMutation({ mutationFn: RejectRegistration, onSettled })
  const isSaving = approve.isPending || reject.isPending

  return (
    <Section
      title='Cadastros aguardando aprovação'
      isLoading={isLoading}
      isError={isError}
      error={approve.error ?? reject.error}
      emptyMessage={data?.length === 0 && 'Nenhum cadastro aguardando.'}
    >
      {data?.map((r) => (
        <Row
          key={r.id}
          title={r.username}
          detail={`${r.email} · enviado em ${formatDate(r.created_at)}`}
        >
          <ConfirmButton
            label='Recusar'
            confirmLabel='Confirmar recusa'
            disabled={isSaving}
            onConfirm={() => {
              approve.reset()
              reject.mutate(r.id)
            }}
          />
          <Button
            disabled={isSaving}
            onClick={() => {
              reject.reset()
              approve.mutate(r.id)
            }}
          >
            Aprovar
          </Button>
        </Row>
      ))}
    </Section>
  )
}

function Invitations() {
  const queryClient = useQueryClient()
  const { data, isLoading, isError } = useQuery({
    queryKey: ['admin-invitations'],
    queryFn: ({ signal }) => GetInvitations(signal),
  })
  const onSettled = () =>
    queryClient.invalidateQueries({ queryKey: ['admin-invitations'] })
  const create = useMutation({ mutationFn: CreateInvitation, onSettled })
  const revoke = useMutation({ mutationFn: RevokeInvitation, onSettled })

  function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const form = e.currentTarget
    revoke.reset()
    create.mutate(String(new FormData(form).get('email')), {
      onSuccess: () => form.reset(),
    })
  }

  return (
    <Section
      title='Convites'
      isLoading={isLoading}
      isError={isError}
      error={create.error ?? revoke.error}
      emptyMessage={data?.length === 0 && 'Nenhum convite aberto.'}
      header={
        <>
          <form onSubmit={submit} className='flex items-end gap-3'>
            <Input
              type='email'
              name='email'
              label='Email de quem você quer convidar'
              maxLength={255}
              required
            />
            <Button type='submit' disabled={create.isPending}>
              Convidar
            </Button>
          </form>
          {create.data && (
            <InvitationLink key={create.data.token} invitation={create.data} />
          )}
        </>
      }
    >
      {data?.map((i) => (
        <Row
          key={i.id}
          title={i.email}
          detail={`Vale até ${formatDate(i.expires_at)}`}
        >
          <ConfirmButton
            label='Cancelar convite'
            confirmLabel='Confirmar cancelamento'
            disabled={revoke.isPending}
            onConfirm={() => {
              // The link above may be the one that just stopped working.
              create.reset()
              revoke.mutate(i.id)
            }}
          />
        </Row>
      ))}
    </Section>
  )
}

function Accounts({ currentUserId }: { currentUserId: string }) {
  const queryClient = useQueryClient()
  const { data, isLoading, isError } = useQuery({
    queryKey: ['admin-accounts'],
    queryFn: ({ signal }) => GetAccounts(signal),
  })
  const change = useMutation({
    mutationFn: (request: () => Promise<void>) => request(),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: ['admin-accounts'] }),
  })

  const describe = (a: Account) =>
    [
      a.email,
      a.global_role === 'NITE_ADMIN' ? 'administrador' : 'membro',
      a.deactivated && 'conta desativada',
    ]
      .filter(Boolean)
      .join(' · ')

  return (
    <Section
      title='Contas'
      isLoading={isLoading}
      isError={isError}
      error={change.error}
      emptyMessage={false}
    >
      {data?.map((a) => (
        <Row
          key={a.id}
          title={a.id === currentUserId ? `${a.username} (você)` : a.username}
          detail={describe(a)}
        >
          {a.deactivated && (
            <Button
              disabled={change.isPending}
              onClick={() => change.mutate(() => ReactivateAccount(a.id))}
            >
              Reativar
            </Button>
          )}
          {!a.deactivated && a.id !== currentUserId && (
            <>
              {a.global_role === 'MEMBER' ? (
                <ConfirmButton
                  key='promote'
                  label='Tornar administrador'
                  confirmLabel='Confirmar promoção'
                  disabled={change.isPending}
                  onConfirm={() =>
                    change.mutate(() => UpdateGlobalRole(a.id, 'NITE_ADMIN'))
                  }
                />
              ) : (
                <ConfirmButton
                  key='demote'
                  label='Tornar membro'
                  confirmLabel='Confirmar mudança'
                  disabled={change.isPending}
                  onConfirm={() =>
                    change.mutate(() => UpdateGlobalRole(a.id, 'MEMBER'))
                  }
                />
              )}
              <ConfirmButton
                label='Desativar'
                confirmLabel='Confirmar desativação'
                disabled={change.isPending}
                onConfirm={() => change.mutate(() => DeactivateAccount(a.id))}
              />
            </>
          )}
        </Row>
      ))}
    </Section>
  )
}

function InvitationLink({ invitation }: { invitation: NewInvitation }) {
  const [copied, setCopied] = useState(false)
  const link = `${window.location.origin}/register?invite=${invitation.token}`

  async function copy() {
    try {
      await navigator.clipboard.writeText(link)
      setCopied(true)
    } catch (error) {
      // The link stays selectable, so it can still be copied by hand.
      console.error('Erro ao copiar o convite: ', error)
    }
  }

  return (
    <div className='flex flex-col gap-2 rounded-md border border-(--accent) p-3'>
      <p className='text-sm text-(--textSecondary)'>
        Envie este link para {invitation.email}. Ele funciona uma vez, até{' '}
        {formatDate(invitation.expires_at)}, e não será mostrado de novo.
      </p>
      <div className='flex items-end gap-3'>
        <Input
          label='Link do convite'
          value={link}
          readOnly
          onFocus={(e) => e.currentTarget.select()}
        />
        <Button type='button' onClick={copy}>
          {copied ? 'Copiado' : 'Copiar'}
        </Button>
      </div>
    </div>
  )
}

interface SectionProps {
  title: string
  isLoading: boolean
  isError: boolean
  error: Error | null
  emptyMessage: string | false
  header?: React.ReactNode
  children: React.ReactNode
}

function Section({
  title,
  isLoading,
  isError,
  error,
  emptyMessage,
  header,
  children,
}: SectionProps) {
  return (
    <section className='flex flex-col gap-4'>
      <h2 className='text-lg font-semibold text-(--textPrimary)'>{title}</h2>
      {header}
      {error && (
        <p role='alert' className='text-sm text-red-500'>
          {apiErrorMessage(error, 'Não foi possível salvar a alteração.')}
        </p>
      )}
      {isLoading && <p className='text-(--textMuted)'>Carregando...</p>}
      {isError && (
        <p role='alert' className='text-sm text-red-500'>
          Não foi possível carregar esta lista.
        </p>
      )}
      {emptyMessage && <p className='text-(--textMuted)'>{emptyMessage}</p>}
      <ul className='flex flex-col gap-2'>{children}</ul>
    </section>
  )
}

function Row({
  title,
  detail,
  children,
}: {
  title: string
  detail: string
  children: React.ReactNode
}) {
  return (
    <li className='flex flex-wrap items-center justify-between gap-3 rounded-md border border-(--border) p-3'>
      <div className='min-w-0'>
        <p className='font-medium break-words text-(--textPrimary)'>{title}</p>
        <p className='text-sm break-words text-(--textSecondary)'>{detail}</p>
      </div>
      <div className='flex items-center gap-2'>{children}</div>
    </li>
  )
}

/** Asks for a second click, for actions that take something away or give power. */
function ConfirmButton({
  label,
  confirmLabel,
  disabled,
  onConfirm,
}: {
  label: string
  confirmLabel: string
  disabled: boolean
  onConfirm: () => void
}) {
  const [isAsking, setIsAsking] = useState(false)

  return (
    <button
      type='button'
      disabled={disabled}
      onBlur={() => setIsAsking(false)}
      onClick={() => {
        if (isAsking) onConfirm()
        setIsAsking(!isAsking)
      }}
      className='cursor-pointer rounded-sm border border-(--border) px-2 py-1.5 text-red-500 transition-colors hover:bg-(--accentedBg)'
    >
      {isAsking ? confirmLabel : label}
    </button>
  )
}
