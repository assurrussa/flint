import { useEffect, useRef, useState } from 'react'
import { clients, copyExample, examples, hasStandalonePackage, loadExamples, sourceFor } from '../shared/componentExamples.ts'
import ButtonExample from '../shared/examples/Button.tsx'
import { Select } from './Controls.tsx'
import { useLocale } from './locale.ts'
import { Button, Tabs } from './primitives.tsx'

interface Props {
  name: string
  select: (name: string) => void
  openShell: () => void
}

export function ComponentExamples({ name, select, openShell }: Props) {
  const { t } = useLocale()
  const [generation, reset] = useState(0)
  const [notice, setNotice] = useState('')
  const [target, setTarget] = useState('panel')
  const [language, setLanguage] = useState('React')
  const code = useRef<HTMLPreElement>(null)
  const [catalog, setCatalog] = useState<typeof import('./exampleCatalog.ts')>()
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    if (catalog || failed) return
    return loadExamples(name, () => {
      void import('./exampleCatalog.ts').then(setCatalog, () => setFailed(true))
    })
  }, [name, catalog, failed])
  const Preview = name === 'Button' ? ButtonExample : catalog?.previews['../shared/examples/' + name + '.tsx']
  async function copy() {
    const element = code.current
    if (!element) return
    const message = await copyExample(element)
    if (element === code.current) setNotice(message)
  }

  return <section className="flint-panel flint-section flint-examples" aria-labelledby="gallery-components">
    <header>
      <h2 id="gallery-components">{t('Explore components')}</h2>
      <Select value={name} aria-label={t('Select a component')}
        onChange={event => { select(event.currentTarget.value); setNotice('') }}>
        {examples.map(key => <option key={key}>{key}</option>)}
      </Select>
    </header>
    {!Preview ? <p role="status">{t(failed ? 'Could not load the examples. Reload the page.' : 'Loading…')}</p> :
    <div className="flint-example-workspace">
      <section aria-labelledby="example-preview">
        <header>
          <h3 id="example-preview">{t('Live preview')}</h3>
          {name !== 'Shell' && <Button variant="secondary" icon="refresh"
            onClick={() => reset(n => n + 1)}>{t('Reset preview')}</Button>}
        </header>
        <div className="flint-example-preview" data-example={name}>
          {name === 'Shell'
            ? <Button onClick={openShell}>{t('Preview full page')}</Button>
            : <Preview key={name + generation} />}
        </div>
      </section>
      <section className="flint-example-source" aria-label={t('Example code')}>
        {hasStandalonePackage(name) && <Select aria-label={t('Example package')} value={target}
          onChange={event => { setTarget(event.currentTarget.value); setNotice('') }}>
          <option value="panel">{t('Panel SDK')}</option>
          <option value="standalone">{t('Standalone components')}</option>
        </Select>}
        <Tabs items={clients} activeKey={language} label={t('Example language')}
          onChange={key => { setLanguage(key); setNotice('') }}>
          {item => <pre key={name + item.key + target} ref={code} tabIndex={0}>
            <code>{sourceFor(name, item.key, target === 'standalone', catalog?.sources)}</code>
          </pre>}
        </Tabs>
        <footer>
          <span role="status">{notice && t(notice)}</span>
          <Button variant="secondary" onClick={() => void copy()}>{t('Copy code')}</Button>
        </footer>
      </section>
    </div>}
  </section>
}
