import { type RefObject, useState } from 'react'

import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

export type PreviewImage = { src: string; alt: string }

function PreviewContent({ image }: { image: PreviewImage }) {
  const { t } = useLocale()
  const [actualSize, setActualSize] = useState(false)
  const [failed, setFailed] = useState(false)
  const [naturalSize, setNaturalSize] = useState<{ inlineSize: number; blockSize: number }>()
  return <>
    <div className="flint-image-preview-body" tabIndex={actualSize ? 0 : undefined} data-actual={actualSize || undefined}>
      {failed ? <p role="status">{t('Image could not be loaded.')}</p>
        : <img src={image.src} alt={image.alt} referrerPolicy="no-referrer" style={actualSize ? naturalSize : undefined}
          onLoad={({ currentTarget: img }) => setNaturalSize({ inlineSize: img.naturalWidth, blockSize: img.naturalHeight })}
          onError={() => setFailed(true)} />}
    </div>
    {!failed && <footer>
      <button className="flint-button flint-button-secondary" type="button" disabled={!naturalSize} onClick={() => setActualSize(size => !size)}>
        {t(actualSize ? 'Fit to window' : 'Actual size')}
      </button>
    </footer>}
  </>
}

export function ImagePreview({ dialog, image, onClose, prefix = '' }: {
  prefix?: string
  dialog: RefObject<HTMLDialogElement | null>; image: PreviewImage | null; onClose: () => void
}) {
  const { t } = useLocale()
  return <dialog ref={dialog} className="flint-image-preview flint-list-dialog" aria-labelledby={prefix + "flint-image-preview-title"}
    onClose={onClose} onClick={event => { if (event.target === event.currentTarget) event.currentTarget.close() }}>
    <div className="flint-image-preview-panel">
      <header>
        <h2 id={prefix + "flint-image-preview-title"}>{image?.alt || t('Image preview')}</h2>
        <button className="flint-list-action" type="button" aria-label={t('Close image preview')} onClick={() => dialog.current?.close()}>
          <Icon name="close" />
        </button>
      </header>
      {image && <PreviewContent key={image.src} image={image} />}
    </div>
  </dialog>
}
