import { GetProjectById } from '@/api'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { isAxiosError } from 'axios'

/** The API answers 404 for what does not exist and for what may not be seen. */
export const isMissing = (error: unknown) =>
  isAxiosError(error) && error.response?.status === 404

/** Retries a failed request, but not one for something that does not exist. */
export const retryUnlessMissing = (failures: number, error: unknown) =>
  !isMissing(error) && failures < 2

/** The project, or an error when it does not exist or the person may not see it. */
export const useProject = (projectId: string) =>
  useQuery({
    queryKey: ['project', projectId],
    queryFn: () => GetProjectById(projectId),
    retry: retryUnlessMissing,
  })

/**
 * Runs a change to the members of a project, then reloads everything that shows
 * who takes part in it. It reloads after an error too, because the usual reason
 * is that someone else made a change first.
 */
export function useMembershipChange(projectId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (request: () => Promise<void>) => request(),
    onSettled: () =>
      Promise.all(
        [
          ['project', projectId],
          ['membership', projectId],
          ['project-members', projectId],
          ['my-projects'],
          ['my-invitations'],
          ['explore-projects'],
        ].map((queryKey) => queryClient.invalidateQueries({ queryKey })),
      ),
  })
}
