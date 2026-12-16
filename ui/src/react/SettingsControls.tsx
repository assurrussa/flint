import { useId, useLayoutEffect, useState, useSyncExternalStore } from 'react'

import { currentAppearance, palettes, type ProjectAppearance as Project } from '../shared/appearance.ts'
import type { ShellProps } from '../shared/contracts.ts'
import { currentLocale } from '../shared/locale.ts'
import { settingsDraft } from '../shared/settingsDraft.ts'
import { useLocale } from './locale.ts'
import { ModeSelect } from './ModeSelect.tsx'
import { AppearancePreview, ProjectAppearance } from './ProjectAppearance.tsx'

export function ThemeSetting({ themeUrl }: ShellProps) {
  return themeUrl ? <ModeSelect label="Personal color mode" url={themeUrl} /> : null
}

export function LocaleSetting({ localeUrl, locales }: ShellProps) {
  const id = useId()
  const { language, saving, error, locales: activeLocales, t } = useLocale()
  if (!localeUrl) return null
  const options = locales?.length ? locales : activeLocales

  return (
    <div className="flint-mode">
      <label htmlFor={id}>{t('Interface language')}</label>
      <select id={id} value={language} disabled={saving}
              onChange={event => void currentLocale.save(localeUrl, event.target.value)}>
        {options.map(option => (
          <option key={option.code} value={option.code} lang={option.code}>{option.label}</option>
        ))}
      </select>
      {error && <p className="flint-field-error" role="status">{t(error)}</p>}
    </div>
  )
}

export function AppearanceSetting() {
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
