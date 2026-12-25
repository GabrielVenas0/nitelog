import { apiErrorMessage } from '@/api'

interface SectionProps {
  title: string
  isLoading: boolean
  isError: boolean
  error: Error | null
  emptyMessage: string | false
  header?: React.ReactNode
  children: React.ReactNode
}

export function Section({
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

export function Row({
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
