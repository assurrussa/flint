import { useLayoutEffect, useRef } from 'react'
import type { Brand } from '../shared/contracts.ts'
import { guardAccountForm } from '../shared/settingsDraft.ts'
import { csrfToken } from '../shared/request.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

export function BrandEditor({ brand }: { brand?: Brand }) {
  const { t } = useLocale()
  const form = useRef<HTMLFormElement>(null)
  useLayoutEffect(() => guardAccountForm(form.current), [brand?.editUrl, brand?.revision])
  if (!brand?.editUrl) return null

  return (
    <section className="flint-brand-editor">
      <h3>{t('Project brand')}</h3>
      <form ref={form} className="flint-account-form" method="post" action={brand.editUrl} encType="multipart/form-data">
        <input type="hidden" name="_token" value={csrfToken()} />
        <input type="hidden" name="revision" value={brand.revision} />
        <label>{t('Brand name')}<input name="name" defaultValue={brand.name} required /></label>
        <div className="flint-brand-files">
          {(['light', 'dark'] as const).map(mode => (
            <div key={mode}>
              <label>{t(mode === 'light' ? 'Light theme logo' : 'Dark theme logo')}
                <input type="file" name={mode} accept="image/png,image/webp" aria-describedby="flint-brand-file-help" />
              </label>
              {(mode === 'light' ? brand.logoLightUrl : brand.logoDarkUrl) && <label className="flint-account-check">
                <input type="checkbox" name={'remove_' + mode} value="1" />{t('Remove logo')}
              </label>}
            </div>
          ))}
        </div>
        <p className="flint-field-hint" id="flint-brand-file-help">{t('PNG or WebP, up to 1 MiB and 1024 × 1024 pixels.')}</p>
        <button className="flint-button" type="submit"><Icon name="check" />{t('Save brand')}</button>
      </form>
    </section>
  )
}
