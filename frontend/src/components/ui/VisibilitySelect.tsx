import { useState } from 'react'
import type { Visibility } from '@/types'
import { Select } from './Select'

const descriptions: Record<Visibility, string> = {
  PRIVATE:
    'Só quem participa vê o projeto. Para entrar, é preciso um convite ou a aprovação de um gerente.',
  PUBLIC:
    'Qualquer pessoa pode ver o projeto e as tarefas. Membros da NITe entram sem aprovação.',
}

/** A form field named "visibility" that explains the chosen option. */
export function VisibilitySelect({
  defaultValue,
}: {
  defaultValue: Visibility
}) {
  const [visibility, setVisibility] = useState(defaultValue)

  return (
    <div className='flex flex-col gap-1.5'>
      <Select
        name='visibility'
        label='Visibilidade'
        value={visibility}
        onChange={(e) => setVisibility(e.target.value as Visibility)}
      >
        <option value='PRIVATE'>Privado</option>
        <option value='PUBLIC'>Público</option>
      </Select>
      <p className='text-sm text-(--textSecondary)'>
        {descriptions[visibility]}
      </p>
    </div>
  )
}
