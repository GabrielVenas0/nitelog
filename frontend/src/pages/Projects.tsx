import {
  DeclineProjectInvitation,
  GetExploreProjects,
  GetMyProjectInvitations,
  GetMyProjects,
  JoinProject,
} from '@/api'
import { ProjectCard } from '@/components'
import { Button, ConfirmButton, Row, Section } from '@/components/ui'
import { useMembershipChange } from '@/hooks'
import type { ExploreProject, ProjectInvitation } from '@/types'
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'

const visibilityNames = {
  PUBLIC: 'Projeto público',
  PRIVATE: 'Projeto privado',
}

export function Projects() {
  return (
    <div className='flex max-w-5xl flex-col gap-10'>
      <Invitations />
      <section className='flex flex-col gap-4'>
        <h2 className='text-lg font-semibold text-(--textPrimary)'>
          Meus projetos
        </h2>
        <MyProjects />
      </section>
      <Explore />
    </div>
  )
}

export function MyProjects() {
  const { data, isLoading, isError } = useQuery({
    queryKey: ['my-projects'],
    queryFn: ({ signal }) => GetMyProjects(signal),
  })

  if (isLoading) return <p>Buscando projetos...</p>
  if (isError)
    return (
      <p role='alert' className='text-sm text-red-500'>
        Não foi possível carregar seus projetos.
      </p>
    )
  if (!data?.length) return <p>Nenhum projeto</p>

  return (
    <div className='grid grid-cols-6 gap-4'>
      {data.map((p) => (
        <ProjectCard key={p.id} {...p} />
      ))}
    </div>
  )
}

/** Shown only when there is something to answer. */
function Invitations() {
  const { data } = useQuery({
    queryKey: ['my-invitations'],
    queryFn: ({ signal }) => GetMyProjectInvitations(signal),
  })
  if (!data?.length) return null

  return (
    <Section
      title='Convites para você'
      isLoading={false}
      isError={false}
      error={null}
      emptyMessage={false}
    >
      {data.map((p) => (
        <InvitationRow key={p.id} project={p} />
      ))}
    </Section>
  )
}

function InvitationRow({ project }: { project: ProjectInvitation }) {
  const change = useMembershipChange(project.id)

  return (
    <Row title={project.name} detail={visibilityNames[project.visibility]}>
      <ConfirmButton
        label='Recusar'
        confirmLabel='Confirmar recusa'
        disabled={change.isPending}
        onConfirm={() =>
          change.mutate(() => DeclineProjectInvitation(project.id))
        }
      />
      <Button
        disabled={change.isPending}
        onClick={() => change.mutate(() => JoinProject(project.id))}
      >
        Aceitar
      </Button>
    </Row>
  )
}

/** Invitations have their own list, so they are left out here. */
function Explore() {
  const { data, isLoading, isError } = useQuery({
    queryKey: ['explore-projects'],
    queryFn: ({ signal }) => GetExploreProjects(signal),
  })
  const projects = data?.filter((p) => p.membership_status !== 'INVITED')

  return (
    <Section
      title='Outros projetos'
      isLoading={isLoading}
      isError={isError}
      error={null}
      emptyMessage={
        projects?.length === 0 && 'Nenhum outro projeto público no momento.'
      }
    >
      {projects?.map((p) => (
        <ExploreRow key={p.id} project={p} />
      ))}
    </Section>
  )
}

function ExploreRow({ project }: { project: ExploreProject }) {
  // The project page explains how to get in and shows what the API answers.
  return (
    <Row title={project.name} detail={visibilityNames[project.visibility]}>
      <Link
        to={`/projects/${project.id}/kanban`}
        className='rounded-sm border border-(--border) px-2 py-1.5 text-(--textPrimary) hover:bg-(--accentedBg)'
      >
        Ver projeto
      </Link>
    </Row>
  )
}
