import { useId } from 'react'

import { appearanceStyle, type PreviewMode, type ProjectAppearance, type ProjectEditor } from '../shared/appearance.ts'
import { gradientControls, gradientSpeeds, selectSpeed, type GradientSpeed } from '../shared/buttonGradients.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

export function GradientControls({ draft, editor, mode }: {
  draft: ProjectAppearance
  editor: ProjectEditor
  mode: PreviewMode
}) {
  const { t } = useLocale()
  const id = useId()
  const { animated, choices, speed } = gradientControls(draft)
  const style = appearanceStyle(draft)
  function changeSpeed(next: GradientSpeed) {
    if (next !== speed) editor.set(selectSpeed(draft, next))
  }
  return (
    <div className="flint-gradients">
      <div className="flint-gradient-heading">
        <span className="flint-gradient-icon" aria-hidden="true"><Icon name="filters" /></span>
        <h3>{t('Button gradient animation')}</h3>
        <button type="button" className="flint-gradient-switch" role="switch" aria-checked={animated}
                onClick={() => changeSpeed(animated ? 'static' : 'slow')}>
          {t('Animate gradient')}<span aria-hidden="true" />
        </button>
      </div>
      <div className="flint-gradient-presets" role="group" aria-labelledby={id + '-presets'} data-animated={animated}>
        <p id={id + '-presets'}>{t('Gradient presets')}</p>
        {choices.map(choice => (
          <button key={choice.name} type="button" aria-pressed={choice.selected} onClick={() => editor.set(choice.patch)}>
            <span aria-hidden="true" style={{ backgroundImage: choice.backgroundImage, animationDuration: style['--flint-gradient-duration'] }} />
            {choice.name}{choice.selected && <Icon name="check" />}
          </button>
        ))}
      </div>
      <div className="flint-gradient-examples">
        <div>
          <p id={id + '-speed'}>{t('Animation speed')}</p>
          <div className="flint-gradient-speed" role="group" aria-labelledby={id + '-speed'}>
            {(Object.keys(gradientSpeeds) as GradientSpeed[]).map(key => (
              <button type="button" key={key} aria-pressed={speed === key} onClick={() => changeSpeed(key)}>
                {t(gradientSpeeds[key])}
              </button>
            ))}
          </div>
        </div>
        <div className="flint-gradient-sample" data-palette={draft.palette} data-theme-mode={mode}
             style={style}>
          <span className="flint-button"><Icon name="check" />{t('Sample button')}</span>
          <span className="flint-button flint-button-secondary">{t('Cancel')}</span>
        </div>
      </div>
    </div>
  )
}
