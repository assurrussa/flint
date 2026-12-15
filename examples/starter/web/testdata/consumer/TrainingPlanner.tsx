import { useMemo, useState } from 'react'
import { ChoicePicker, Shell, type ChoiceValue, type ShellProps } from '@assurrussa/flint-react'
import { resolveInstructors } from './instructors'

export default function TrainingPlanner({ instructorsURL, ...shell }: ShellProps & { instructorsURL: string }) {
  const [selected, setSelected] = useState<ChoiceValue>(['1'])
  const resolve = useMemo(() => resolveInstructors(instructorsURL), [instructorsURL])

  return <Shell {...shell} title="Training planner">
    <h1>Training planner</h1>
    <label htmlFor="shortlist">Shortlist</label>
    <ChoicePicker id="shortlist" label="Shortlist" multiple maxItems={2} source={instructorsURL}
      resolve={resolve} value={selected} onChange={setSelected} />
  </Shell>
}
