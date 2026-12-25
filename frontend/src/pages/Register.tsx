import { apiErrorMessage, GetInvitationEmail, RegisterApi } from '@/api'
import { Button, Input } from '@/components/ui'
import { useAuth } from '@/hooks/auth'
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'

export function Register() {
  const navigate = useNavigate()
  const { setUser } = useAuth()
  const [searchParams] = useSearchParams()
  const invitationToken = searchParams.get('invite')
  const [error, setError] = useState('')
  const [isWaiting, setIsWaiting] = useState(false)

  const invitation = useQuery({
    queryKey: ['invitation', invitationToken],
    queryFn: ({ signal }) => GetInvitationEmail(invitationToken!, signal),
    enabled: !!invitationToken,
    // The invitation is spent on submit, so do not check it again meanwhile.
    staleTime: Infinity,
  })

  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const formData = new FormData(e.currentTarget)

    setError('')
    try {
      const user = await RegisterApi({
        username: formData.get('username'),
        password: formData.get('password'),
        email: formData.get('email'),
        invitationToken,
      })
      if (!user) {
        setIsWaiting(true)
        return
      }
      setUser(user)
      navigate('/foryou')
    } catch (error) {
      console.error('Erro ao criar conta: ', error)
      setError(apiErrorMessage(error, 'Não foi possível criar a conta.'))
    }
  }

  if (isWaiting) {
    return (
      <RegisterCard title='Cadastro enviado'>
        <p className='text-(--textSecondary)'>
          Um administrador precisa aprovar sua conta. Depois disso, entre com o
          usuário e a senha que você escolheu.
        </p>
        <Link to='/login' className='text-blue-500 hover:text-blue-600'>
          Ir para o login
        </Link>
      </RegisterCard>
    )
  }

  if (invitationToken && invitation.isPending) {
    return (
      <RegisterCard title='Convite'>
        <p className='text-(--textSecondary)'>Verificando o convite...</p>
      </RegisterCard>
    )
  }

  if (invitationToken && !invitation.data) {
    return (
      <RegisterCard title='Convite'>
        <p role='alert' className='text-(--textSecondary)'>
          {invitation.isError
            ? 'Não foi possível verificar o convite. Tente de novo em instantes.'
            : 'Este convite não existe, já foi usado ou expirou. Peça um novo a um administrador.'}
        </p>
        <Link to='/login' className='text-blue-500 hover:text-blue-600'>
          Ir para o login
        </Link>
      </RegisterCard>
    )
  }

  return (
    <RegisterCard title={invitationToken ? 'Criar conta' : 'Solicitar acesso'}>
      <form onSubmit={submit} className='flex flex-col gap-4'>
        {!invitationToken && (
          <p className='text-sm text-(--textSecondary)'>
            O Nitelog é para membros da NITe. Um administrador aprova cada novo
            cadastro.
          </p>
        )}
        <Input
          type='text'
          name='username'
          label='Usuário'
          autoComplete='username'
          maxLength={100}
          required
        />
        <Input
          type='email'
          name='email'
          label='Email'
          autoComplete='email'
          defaultValue={invitation.data ?? ''}
          readOnly={!!invitationToken}
          maxLength={255}
          required
        />
        <Input
          type='password'
          name='password'
          label='Senha (8 a 24 caracteres)'
          autoComplete='new-password'
          minLength={8}
          maxLength={24}
          required
        />

        {error && (
          <p role='alert' className='text-sm text-red-500'>
            {error}
          </p>
        )}

        <p className='text-(--textSecondary)'>
          Já possui uma conta?{' '}
          <Link to='/login' className='text-blue-500 hover:text-blue-600'>
            Entre
          </Link>
        </p>

        <Button type='submit'>
          {invitationToken ? 'Criar conta' : 'Enviar cadastro'}
        </Button>
      </form>
    </RegisterCard>
  )
}

function RegisterCard({
  title,
  children,
}: {
  title: string
  children: React.ReactNode
}) {
  return (
    <div className='flex h-screen items-center justify-center'>
      <div className='flex w-xs flex-col gap-4 rounded-sm border border-(--border) p-6'>
        <h1 className='text-center text-2xl font-semibold text-(--textPrimary)'>
          {title}
        </h1>
        {children}
      </div>
    </div>
  )
}
