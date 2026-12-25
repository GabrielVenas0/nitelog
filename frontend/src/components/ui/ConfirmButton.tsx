import { useState } from 'react'

/** Asks for a second click, for actions that take something away or give power. */
export function ConfirmButton({
  label,
  confirmLabel,
  disabled,
  onConfirm,
}: {
  label: string
  confirmLabel: string
  disabled: boolean
  onConfirm: () => void
}) {
  const [isAsking, setIsAsking] = useState(false)

  return (
    <button
      type='button'
      disabled={disabled}
      onBlur={() => setIsAsking(false)}
      onClick={() => {
        if (isAsking) onConfirm()
        setIsAsking(!isAsking)
      }}
      className='cursor-pointer rounded-sm border border-(--border) px-2 py-1.5 text-red-500 transition-colors hover:bg-(--accentedBg)'
    >
      {isAsking ? confirmLabel : label}
    </button>
  )
}
