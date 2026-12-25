import { Outlet, useParams } from 'react-router-dom'
import { Header } from './Header'
import { ProjectSidebar } from './ProjectSidebar'
import { Sidebar } from './Sidebar'
import { CreateModal, JoinPanel, ProjectDropdown } from '../ui'
import { isMissing, useProject } from '@/hooks'

export function ProjectLayout() {
  const { id } = useParams<{ id: string }>()
  if (!id) return <div>ID do projeto inválido.</div>
  // The key starts over when the person switches projects.
  return <ProjectPage key={id} projectId={id} />
}

function ProjectPage({ projectId }: { projectId: string }) {
  // After leaving or being removed, the reload fails and `data` is the old copy.
  const { data, isLoading, error } = useProject(projectId)
  const project = isMissing(error) ? undefined : data

  return (
    <div className='flex h-screen w-full flex-col overflow-hidden bg-(--bg) transition-colors'>
      <Header pName={project?.name} />

      <div className='flex flex-1 overflow-hidden'>
        {project ? <ProjectSidebar projectId={projectId} /> : <Sidebar />}

        <main className='flex-1 overflow-x-hidden overflow-y-auto border-t border-(--border) p-12'>
          {!isLoading && !project?.project_role && (
            <div className='mb-6 max-w-3xl'>
              <JoinPanel projectId={projectId} />
            </div>
          )}
          {project && <Outlet />}
        </main>
      </div>

      <CreateModal />
      <ProjectDropdown project={project} />
    </div>
  )
}
