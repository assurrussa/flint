import type { ShellProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { previewText } from '../shared/rolePreview.ts'
import { useLocale } from './locale.ts'
import { Shell } from './Shell.tsx'

export function RolePreviewPage(props: ShellProps) {
  const view = props.rolePreview
  const { language, t } = useLocale()
  const text = (message: string) => previewText(language, message, t)
  if (!view) return null
  const title = localized(language, view.title, view.titles)
  return <Shell {...props} title={title}>
    <div className="flint-role-banner" role="status">
      <strong>{text('Preview as')}: {view.name}</strong>
      <a className="flint-button flint-button-secondary" href={view.exitUrl}>{text('Exit preview')}</a>
    </div>
    <header className="flint-heading"><h1>{title}</h1></header>
    <section className="flint-panel flint-section">
      <p>{text('Role grants shown here do not verify access to individual records. No live records are loaded.')}</p>
      {view.status === 'depends' && <p>{text('Depends on application rules')}</p>}
      {view.actions.length > 0 && <ul className="flint-role-permissions">
        {view.actions.map(action => <li key={action.permission}>
          <button className="flint-button flint-button-secondary" disabled title={action.status === 'depends' ? text('Depends on application rules') : undefined}>
            {text(action.label)}
          </button>
        </li>)}
      </ul>}
    </section>
  </Shell>
}
