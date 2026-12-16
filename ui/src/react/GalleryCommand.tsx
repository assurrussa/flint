import { useEffect } from 'react'
import { galleryCommand, type GalleryRoutes } from '../shared/galleryCommand.ts'
import { useCommandEditor, useDraftGuard } from './hooks.ts'
import { useLocale } from './locale.ts'
import { Button, Modal } from './primitives.tsx'

export function GalleryCommand({ routes, apply }: { routes: GalleryRoutes; apply: (value: number) => void }) {
  const { t } = useLocale()
  const { state, setValue, preview, confirm } = useCommandEditor({ quantity: 25 }, galleryCommand(routes))
  const quantity = Number(state.values.quantity)
  useDraftGuard(state.dirty || state.busy)
  useEffect(() => { if (state.applied) apply(quantity) }, [state.applied, quantity, apply])
  const cancel = () => setValue('quantity', quantity)
  return <form className="flint-panel flint-section" onSubmit={event => { event.preventDefault(); void preview() }}>
    <h2>{t('Stock adjustment')}</h2>
    <div className="flint-field">
      <label htmlFor="gallery-quantity">{t('New quantity')} · LT-002</label>
      <input id="gallery-quantity" type="number" value={quantity} disabled={state.busy || state.applied}
        onChange={event => setValue('quantity', Number(event.target.value))} />
    </div>
    {state.errors.quantity && <p role="alert">{t(state.errors.quantity)}</p>}
    {state.message && <p role="status">{t(state.message)}</p>}
    {state.applied ? <p role="status">{t('Sample table updated.')}</p> :
      <Button type="submit" loading={state.busy} disabled={state.phase === 'unknown'}>{t('Preview change')}</Button>}
    <Modal title={t('Confirm stock adjustment')} open={!!state.confirmation} onClose={cancel}
      actions={<><Button variant="secondary" onClick={cancel}>{t('Cancel')}</Button>
        <Button onClick={() => void confirm()}>{t('Apply change')}</Button></>}>
      <p>{state.confirmation?.summary}</p>
    </Modal>
  </form>
}
