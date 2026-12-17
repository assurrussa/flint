import { useLocale, type ReactFieldProps } from '@assurrussa/flint-react'
import Code from '@example/flint-catalog/react/Code'

export default function LocalCode(props: ReactFieldProps) {
  const { t } = useLocale()
  return <>
    <Code {...props} />
    <small data-catalog-hint="">{t('catalog.codeHint')}</small>
  </>
}
