import { ExternalLink } from 'lucide-react'

/** Link to the task's GitHub issue. Renders nothing when there is no issue. */
export function IssueLink({ url }: { url: string | null }) {
  if (!url) return null

  return (
    <a
      href={url}
      target='_blank'
      rel='noreferrer'
      onClick={(e) => e.stopPropagation()}
      className='flex w-fit items-center gap-1 text-xs font-medium text-(--accent) hover:underline'
    >
      <ExternalLink size={12} aria-hidden />
      Issue no GitHub
    </a>
  )
}
