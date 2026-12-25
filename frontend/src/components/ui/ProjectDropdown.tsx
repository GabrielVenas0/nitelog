import { GetMyProjects, GetProjectMembers } from '@/api'
import { useDropdown, useModal } from '@/hooks'
import type { ProjectDetails } from '@/types'
import { LayoutTemplate, PlusIcon } from 'lucide-react'
import { Navlink } from './Navlink'
import { useQuery } from '@tanstack/react-query'
import { useEffect } from 'react'
import { Link } from 'react-router-dom'

interface ProjectDropdownProps {
  /** The project that is open, if any. */
  project?: ProjectDetails
}

const actionClass =
  'rounded-md border border-(--border) px-2 py-1 text-(--textSecondary) transition-colors hover:bg-(--fg) hover:text-(--textPrimary)'

export const ProjectDropdown = ({ project }: ProjectDropdownProps) => {
  const isOpen = useDropdown((state) => state.isOpen)
  const closeDropdown = useDropdown((state) => state.closeDropdown)
  const openModal = useModal((state) => state.openModal)

  const { data: projects, isLoading } = useQuery({
    queryKey: ['my-projects'],
    queryFn: ({ signal }) => GetMyProjects(signal),
    staleTime: 1000 * 60 * 5,
    enabled: isOpen,
  })

  const { data: members } = useQuery({
    queryKey: ['project-members', project?.id],
    queryFn: ({ signal }) => GetProjectMembers(project!.id, signal),
    enabled: isOpen && project !== undefined,
  })
  const memberCount = members?.filter((m) => m.status === 'ACTIVE').length

  useEffect(() => {
    if (!isOpen) return
    const handleKeydown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') closeDropdown()
    }
    document.addEventListener('keydown', handleKeydown)
    return () => document.removeEventListener('keydown', handleKeydown)
  }, [isOpen, closeDropdown])

  if (!isOpen) return null

  return (
    <div
      className='fixed inset-0 z-50 flex h-screen items-center justify-center'
      onClick={closeDropdown}
    >
      <div
        className='absolute top-12 left-2 flex rounded-xl border border-(--border) bg-(--bg) shadow-xl'
        onClick={(e) => e.stopPropagation()}
      >
        <div className='flex w-70 flex-col'>
          {project && (
            <div className='flex flex-col gap-2 rounded-t-xl border-b border-(--border) bg-(--bg) p-3'>
              <div className='flex items-center gap-2'>
                {/* em breve criar uma logo e logo do projeto */}
                <LayoutTemplate className='h-10 w-10 text-(--textSecondary)' />
                <div className='flex flex-col'>
                  <span className='text-sm leading-tight font-bold text-(--textPrimary)'>
                    {project.name}
                  </span>
                  {memberCount !== undefined && (
                    <span className='text-xs font-medium text-(--textMuted)'>
                      {memberCount === 1
                        ? '1 membro'
                        : `${memberCount} membros`}
                    </span>
                  )}
                </div>
              </div>

              <div className='flex items-center gap-2 text-xs font-semibold'>
                {project.can_manage && (
                  <Link
                    to={`/projects/${project.id}/settings`}
                    onClick={closeDropdown}
                    className={actionClass}
                  >
                    Configurações
                  </Link>
                )}
                <Link
                  to={`/projects/${project.id}/members`}
                  onClick={closeDropdown}
                  className={actionClass}
                >
                  {project.can_manage ? 'Convidar membros' : 'Ver membros'}
                </Link>
              </div>
            </div>
          )}

          <div className='rounded-b-xl bg-(--bg) px-3 py-2'>
            <div className='flex flex-col'>
              {!isLoading &&
                projects?.map((p) => (
                  <Navlink
                    key={p.id}
                    to={`/projects/${p.id}`}
                    onClick={closeDropdown}
                  >
                    <LayoutTemplate className='h-4 w-4'></LayoutTemplate>
                    {p.name}
                  </Navlink>
                ))}
            </div>

            <div>
              <button
                type='button'
                onClick={() => {
                  closeDropdown()
                  openModal()
                }}
                className='flex w-full items-center gap-2 rounded-md p-1.5 text-sm text-(--accent)/80 transition-colors hover:bg-(--accentedBg) hover:text-(--accent)'
              >
                <PlusIcon className='h-4 w-4'></PlusIcon>Novo espaço
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
