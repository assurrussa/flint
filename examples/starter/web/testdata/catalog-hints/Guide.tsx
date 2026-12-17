import { PageHeader, Panel, useLocale } from '@assurrussa/flint-react'

export default function Guide() {
  const { t } = useLocale()
  return <>
    <PageHeader title={t('catalog.guide')} />
    <Panel>{t('catalog.codeHint')}</Panel>
  </>
}
