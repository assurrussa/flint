import { useEffect, useRef } from 'react'
import { galleryCommand, type GalleryRoutes } from '../shared/galleryCommand.ts'
import { useCommandEditor, useDraftGuard } from './hooks.ts'
import { useLocale } from './locale.ts'
import { Button, FormField, Modal } from './primitives.tsx'

export function GalleryCommand({ routes, quantity: current, apply }: { routes: GalleryRoutes; quantity: number; apply: (value: number) => void }) {
  const { t } = useLocale()
  const { state, setValue, preview, confirm } = useCommandEditor({ quantity: 25 }, galleryCommand(routes))
  const quantity = Number(state.values.quantity)
  const input = useRef<HTMLInputElement>(null)
  const error = state.errors.quantity
  useDraftGuard(state.dirty || state.busy)
  useEffect(() => { if (state.applied) apply(quantity) }, [state.applied, quantity, apply])
  useEffect(() => { if (error) input.current?.focus() }, [error])
  function cancel() {
    setValue('quantity', quantity)
    requestAnimationFrame(() => input.current?.focus())
  }
  return <form className="flint-panel flint-section flint-gallery-stock" aria-labelledby="gallery-stock"
    onSubmit={event => { event.preventDefault(); void preview() }}>
    <div>
      <h2 id="gallery-stock">{t('Stock adjustment')}</h2>
      <p id="gallery-current">{`${t('Desk lamp')} · LT-002 · ${t('In stock')} · ${current}`}</p>
    </div>
    <div className="flint-gallery-adjust">
      <FormField id="gallery-quantity" label={t('New quantity')} error={error && t(error)}>
        <input id="gallery-quantity" ref={input} type="number" value={quantity} disabled={state.locked || state.applied}
          aria-invalid={!!error} aria-describedby={error ? 'gallery-quantity-error' : 'gallery-current'}
          onChange={event => setValue('quantity', Number(event.target.value))} />
      </FormField>
      {state.applied ? <p role="status">{t('Sample table updated.')}</p> :
        <Button type="submit" aria-haspopup="dialog" loading={state.busy} disabled={!state.canPreview}>{t('Preview change')}</Button>}
    </div>
    {state.message && !error && <p className="flint-alert" role="alert">{t(state.message)}</p>}
    <Modal title={t('Confirm stock adjustment')} open={!!state.confirmation} onClose={cancel}
      actions={<><Button variant="secondary" onClick={cancel}>{t('Cancel')}</Button>
        <Button onClick={() => void confirm()}>{t('Apply change')}</Button></>}>
      <p>{state.confirmation?.summary}</p>
    </Modal>
  </form>
}
