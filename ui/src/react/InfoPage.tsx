import type { InfoProps } from '../shared/contracts.ts'
import { localizedTitle } from '../shared/locale.ts'
import { pageBack, pageShell } from '../shared/page.ts'
import { useLocale } from './locale.ts'
import { PageHeader, Panel } from './primitives.tsx'
import { Shell } from './Shell.tsx'

export function InfoPage(props: InfoProps) {
  const { language } = useLocale()
  const { body, back } = props.info
  const title = localizedTitle(language, props.info)
  return (
    <Shell {...pageShell(props)} title={title}>
      <PageHeader title={title} back={pageBack(props, back, language)} />
      <Panel><p>{body}</p></Panel>
    </Shell>
  )
}
