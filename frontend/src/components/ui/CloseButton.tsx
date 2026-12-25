import { forwardRef, type ButtonHTMLAttributes } from 'react'
import { X } from 'lucide-react'

export const CloseButton = forwardRef<
  HTMLButtonElement,
  ButtonHTMLAttributes<HTMLButtonElement>
>(({ ...props }, ref) => {
  return (
    <button
      ref={ref}
      {...props}
      className='cursor-pointer rounded-sm bg-(--border) p-1 text-(--textPrimary) transition-colors duration-500 hover:bg-(--border)/50 hover:text-(--textSecondary)'
      aria-label='Fechar'
      type='button'
    >
      <X />
    </button>
  )
})
