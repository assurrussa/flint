export type WizardAction = 'back' | 'next' | 'skip' | 'finish' | 'saveDraft'

export interface WizardStep {
  key: string
  title: string
  optional?: boolean
  hidden?: boolean
}

// The host owns the active step, answers and validation. Neither renderer
// submits another form or keeps an independent navigation history.
export interface WizardProps {
  steps: readonly WizardStep[]
  step: string
  busy?: boolean
  saveDraft?: boolean
  labels?: Partial<Record<WizardAction | 'progress', string>>
  onAction: (action: WizardAction) => void | Promise<void>
}

const labels = {
  progress: 'Progress', back: 'Back', next: 'Next', skip: 'Skip', finish: 'Confirm', saveDraft: 'Save draft',
}

export function wizardControls(props: WizardProps) {
  const steps = props.steps.filter(step => !step.hidden)
  const index = steps.findIndex(step => step.key === props.step)
  const current = steps[index]
  const last = index === steps.length - 1
  const buttons: WizardAction[] = []
  if (current) {
    if (index > 0) buttons.push('back')
    if (props.saveDraft) buttons.push('saveDraft')
    if (!last && current.optional) buttons.push('skip')
    buttons.push(last ? 'finish' : 'next')
  }
  return {
    steps, index, current, progress: props.labels?.progress ?? labels.progress,
    buttons: buttons.map(key => ({
      key, title: props.labels?.[key] ?? labels[key], primary: key === 'finish' || key === 'next',
    })),
  }
}
