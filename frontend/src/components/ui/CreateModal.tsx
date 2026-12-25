import React, { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import {
  apiErrorMessage,
  CreateProjectApi,
  CreateTaskApi,
  GetMyProjects,
} from '@/api'
import { notifyError } from '@/utility'
import { useQueryClient } from '@tanstack/react-query'
import {
  Select,
  Button,
  Input,
  CloseButton,
  Textarea,
  VisibilitySelect,
} from '@/components'
import type { Project, Visibility } from '@/types'
import { isCancel } from 'axios'
import { useModal } from '@/hooks'

export function CreateModal() {
  const isOpen = useModal((state) => state.isOpen)
  const closeModal = useModal((state) => state.closeModal)

  const [itemType, setItemType] = useState('task')
  const [projects, setProjects] = useState<Project[]>([])
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  // Set when the modal opens inside a project.
  const { id: currentProjectId } = useParams<{ id: string }>()

  useEffect(() => {
    if (!isOpen) return

    const handleKeydown = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && isOpen) {
        closeModal()
      }
    }

    document.addEventListener('keydown', handleKeydown)

    const controller = new AbortController()
    async function loadProjects() {
      try {
        const projectData = await GetMyProjects(controller.signal)
        setProjects(projectData || [])
      } catch (error) {
        if (isCancel(error)) {
          return
        }
        console.error('[GetProjects] Erro no CreateModal: ', error)
      }
    }
    loadProjects()

    return () => {
      document.removeEventListener('keydown', handleKeydown)
      controller.abort()
    }
  }, [isOpen, closeModal])

  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault()

    const formData = new FormData(e.currentTarget)

    if (itemType === 'project') {
      const name = formData.get('projectname')
      if (name == null) return
      const githubRepo = String(formData.get('githubrepo') ?? '').trim()
      try {
        const project = await CreateProjectApi(
          String(name),
          githubRepo || null,
          formData.get('visibility') as Visibility,
        )
        queryClient.invalidateQueries({ queryKey: ['my-projects'] })
        closeModal()
        navigate(`/projects/${project.id}/members`)
      } catch (error) {
        console.error('[CreateProject] Erro no CreateModal: ', error)
        notifyError(apiErrorMessage(error, 'Não foi possível criar o projeto.'))
      }
    } else {
      const projectId = formData.get('project') as string
      const name = formData.get('taskname')
      if (name == null) return
      try {
        await CreateTaskApi(
          projectId,
          String(name),
          String(formData.get('taskdescription') ?? ''),
        )
        queryClient.invalidateQueries({
          queryKey: ['project-tasks', projectId],
        })
        closeModal()
      } catch (error) {
        console.error('[CreateTask] Erro no CreateModal', error)
        notifyError(apiErrorMessage(error, 'Não foi possível criar a tarefa.'))
      }
    }
  }

  if (!isOpen) return null

  return (
    <div
      // Adicionado backdrop-blur-sm para desfoque do fundo
      className='fixed inset-0 z-50 flex h-screen items-center justify-center bg-black/40 backdrop-blur-sm'
      onClick={closeModal}
    >
      <div
        // Aumentado o padding (p-6), arredondamento (rounded-xl) e sombra (shadow-2xl)
        className='flex w-full max-w-md flex-col gap-4 rounded-xl border border-(--border) bg-(--bg) p-6 shadow-2xl'
        onClick={(e) => e.stopPropagation()}
      >
        {/* HEADER DO MODAL */}
        <div className='flex items-center justify-between border-b border-(--border) pb-4'>
          <div>
            <h1 className='text-lg font-bold text-(--textPrimary)'>
              {itemType === 'project' ? 'Novo Projeto' : 'Nova Tarefa'}
            </h1>
            <p className='text-sm text-(--textSecondary)'>
              Preencha os detalhes abaixo para continuar.
            </p>
          </div>
          <CloseButton onClick={closeModal} />
        </div>

        <form onSubmit={submit} className='mt-2 flex flex-col gap-5'>
          <Select
            name='itemType'
            label='O que você deseja criar?'
            onChange={(e) => setItemType(e.target.value)}
            required
          >
            <option value='task'>Tarefa</option>
            <option value='project'>Projeto</option>
          </Select>

          {itemType === 'project' ? (
            <div className='flex flex-col gap-5'>
              <Input
                name='projectname'
                label='Nome do Projeto'
                placeholder='Ex: Sotero SOS'
                required
              />
              <Input
                name='githubrepo'
                label='Repositório do GitHub (opcional)'
                placeholder='Ex: sotero-sos'
                maxLength={100}
              />
              <VisibilitySelect defaultValue='PRIVATE' />
            </div>
          ) : (
            <div className='flex flex-col gap-5'>
              <Select
                // The default only applies once the projects are loaded.
                key={projects.length}
                name='project'
                label='Vincular ao Projeto'
                defaultValue={currentProjectId}
                required
              >
                {projects.length === 0 ? (
                  <option value=''>Sem projetos disponíveis</option>
                ) : (
                  <optgroup label='Seus Projetos'>
                    {projects.map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name}
                      </option>
                    ))}
                  </optgroup>
                )}
              </Select>
              <Input
                name='taskname'
                label='Título da Tarefa'
                placeholder='Ex: Corrigir bug no formulário'
                minLength={3}
                maxLength={100}
                required
              />
              <Textarea
                name='taskdescription'
                label='Descrição (opcional)'
                maxLength={5000}
                rows={4}
              />
            </div>
          )}

          <div className='mt-4 flex justify-end gap-3'>
            <Button type='button' onClick={closeModal}>
              Cancelar
            </Button>
            <Button type='submit'>
              {itemType === 'project' ? 'Criar Projeto' : 'Criar Tarefa'}
            </Button>
          </div>
        </form>
      </div>
    </div>
  )
}
