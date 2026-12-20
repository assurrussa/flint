import { useLayoutEffect, useState, useSyncExternalStore } from 'react'

import { currentAppearance, palettes, type ProjectAppearance as Project } from '../shared/appearance.ts'
import { settingsDraft } from '../shared/settingsDraft.ts'
import { useLocale } from './locale.ts'
import { AppearancePreview, ProjectAppearance } from './ProjectAppearance.tsx'

export default function AppearanceSetting() {
  const { t } = useLocale()
  const { canEditProject, project } = useSyncExternalStore(currentAppearance.subscribe, currentAppearance.getState)
  if (canEditProject) return <ProjectEditorPanel project={project} />

  return (
    <div>
      <p>{t('Current palette is {palette}.', { palette: palettes[project.palette] })}</p>
      <AppearancePreview project={project} />
    </div>
  )
}

function ProjectEditorPanel({ project }: { project: Project }) {
  const [editor] = useState(() => settingsDraft(project))
  useLayoutEffect(() => editor.receive(project), [editor, project])
  return <ProjectAppearance editor={editor} />
}
