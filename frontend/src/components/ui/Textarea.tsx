import { forwardRef, useId, type TextareaHTMLAttributes } from 'react'

interface TextareaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
  label?: string
}

export const Textarea = forwardRef<HTMLTextAreaElement, TextareaProps>(
  ({ label, id, ...props }, ref) => {
    const generatedId = useId()
    const textareaId = id || generatedId
    return (
      <div className='flex w-full flex-col gap-1.5'>
        {label && (
          <label
            htmlFor={textareaId}
            className='text-sm font-semibold text-(--textSecondary)'
          >
            {label}
          </label>
        )}
        <textarea
          ref={ref}
          {...props}
          id={textareaId}
          className='w-full resize-y rounded-md border border-(--border) px-3 py-2 text-sm text-(--textPrimary) transition-all outline-none placeholder:text-(--textMuted) focus:border-(--accent) focus:ring-1 focus:ring-(--accent)'
        />
      </div>
    )
  },
)
