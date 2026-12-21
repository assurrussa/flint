import { appearanceURL } from '../shared/appearance.ts'
import type { ShellProps } from '../shared/contracts.ts'
import { useLocale } from './locale.ts'
import { BrandEditor } from './BrandEditor.tsx'
import AppearanceSetting from './AppearanceSetting.tsx'
import { ThemeSetting } from './SettingsControls.tsx'
import { Shell } from './Shell.tsx'

export function AppearancePage(props: ShellProps) {
  const { t } = useLocale()
  const title = t('Appearance')
  return (
    <Shell {...props} title={title} active={appearanceURL}>
      <header className="flint-heading"><h1>{title}</h1></header>
      <div className="flint-appearance">
        {props.themeUrl && <section className="flint-panel flint-section" aria-labelledby="personal-settings">
          <h2 id="personal-settings">{t('Personal settings')}</h2>
          <ThemeSetting themeUrl={props.themeUrl} />
        </section>}
        <section className="flint-panel flint-section" aria-labelledby="project-settings">
          <h2 id="project-settings">{t('Project appearance')}</h2>
          <AppearanceSetting />
          <BrandEditor brand={props.brand} />
        </section>
      </div>
    </Shell>
  )
}
