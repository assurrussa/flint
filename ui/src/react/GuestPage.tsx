import { Fragment, type ComponentType, type ReactNode } from 'react'
import registry from 'virtual:flint-guest-slots'

import { handleDisclosure } from '../shared/disclosure.ts'
import { guestIcons, guestLocales, guestView } from '../shared/guest.ts'

function Icon({ name }: { name: string }) {
  return <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor"
    strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" focusable="false">
    <path d={guestIcons[name]} />
  </svg>
}

const Layout = registry['flint.guest.layout'] as ComponentType<{ children: ReactNode }> | undefined

export function GuestPage() {
  const { screen, doc, t, csrf, manual, buttonClass, fieldID, fieldLabelID } = guestView()
  const light = doc.logoLight || doc.logoDark
  const dark = doc.logoDark || doc.logoLight
  const locales = guestLocales(screen.utilities)
  const currentLocale = locales.find(item => item.code.toLowerCase() === doc.language.toLowerCase())
  const shortLang = currentLocale?.shortLabel || doc.language.toUpperCase()

  const content = <>
    {screen.utilities && <nav className="auth-utilities" aria-label={t('Interface')}>
      {locales.length > 1 && <details ref={element => element ? handleDisclosure(element) : undefined} className="flint-header-control flint-locale">
        <summary title={t('Language')} aria-label={t('Language') + ' ' + shortLang}>
          <Icon name="language" />{shortLang}
        </summary>
        <div className="flint-header-menu flint-locale-menu">
          {locales.map(option => <a key={option.code} href={option.url} lang={option.code}
            aria-current={option.code.toLowerCase() === doc.language.toLowerCase() ? true : undefined}>
            {option.label}{option.code.toLowerCase() === doc.language.toLowerCase() && <Icon name="check" />}
          </a>)}
        </div>
      </details>}
      <a className="flint-icon-button" href={screen.utilities.theme} aria-label={screen.utilities.themeLabel} title={screen.utilities.themeLabel}><Icon name={doc.mode} /></a>
    </nav>}
    <main className={screen.codes.length ? 'auth-frame auth-frame--wide' : 'auth-frame'} aria-labelledby="auth-title">
      <header className="auth-heading">
        <div className="auth-brand">
          {light ? <><img className="brand-logo brand-logo-light" src={light} alt="" /><img className="brand-logo brand-logo-dark" src={dark} alt="" /></>
            : doc.logo ? <img className="brand-logo" src={doc.logo} alt="" />
              : <span className="auth-brand__mark" aria-hidden="true">{Array.from(doc.brand)[0]}</span>}
          <span>{doc.brand}</span>
        </div>
        <h1 id="auth-title">{screen.title}</h1>
        {screen.summary && <p>{screen.summary}</p>}
      </header>
      <div className="auth-card">
        {screen.notice && <p className="auth-notice" role="status">{screen.notice}</p>}
        {screen.message && <p className="auth-notice" role={doc.screen === 'login' || doc.screen === 'setup' ? 'alert' : 'status'}>{screen.message}</p>}
        {screen.info && <p>{screen.info}</p>}
        {screen.qr && <div className="auth-qr"><p>{t('Scan this QR code with your authenticator app.')}</p>
          <img className="setup-qr" src={screen.qr} alt={t('QR code for your authenticator app')} /></div>}
        {screen.key && <><p>{t('Enter this setup key in your authenticator and choose a time-based code.')}</p>
          <div className="auth-key"><code>{screen.key}</code></div></>}
        {screen.provider && <div className="auth-provider">
          <a href={screen.provider.url} className="auth-button auth-button--sso"><Icon name="sso" />{screen.provider.label}</a>
        </div>}
        {screen.forms.map((form, index) => <form key={form.submit} className={'auth-form' + (form.variant === 'sso' && doc.screen === 'login' ? ' auth-provider' : '')}
          method="post" action={form.action}>
          <input type="hidden" name="_token" value={csrf} autoComplete="off" />
          {Object.entries(form.hidden).filter(([, value]) => value).map(([name, value]) => <input type="hidden" key={name} name={name} value={value} />)}
          {form.fields.map(field => <Fragment key={field.name}>
            <label id={fieldLabelID(field.name)} hidden={field.concealed}>{field.label}
              {field.choices ? <select name={field.name}>{field.choices.map(option => <option key={option.value} value={option.value}>{option.label}</option>)}</select>
                : <span className="auth-input-icon">
                  {(field.type === 'email' || field.type === 'password') && <Icon name={field.type} />}
                  <input id={fieldID(field.name)} name={field.name} type={field.type ?? 'text'}
                    autoComplete={field.auto} placeholder={field.placeholder}
                    aria-describedby={field.hint ? `auth-${index}-${field.name}-hint` : undefined}
                    minLength={field.min} maxLength={field.max} defaultValue={field.value} required={!field.concealed} spellCheck={false} />
                </span>}
            </label>
            {field.hint && <small id={`auth-${index}-${field.name}-hint`} className="auth-field-hint">{field.hint}</small>}
          </Fragment>)}
          {form.remember && <div className="auth-options"><label className="auth-checkbox">
            <input type="checkbox" name="remember" value="1" /> {form.remember}</label>
            {form.forgot && <a href={form.forgot.url}>{form.forgot.label}</a>}</div>}
          <button type="submit" className={buttonClass(form)} name={form.operation ? 'action' : undefined} value={form.operation}>
            {form.variant === 'sso' && <Icon name="sso" />}{form.submit}{form.variant === 'login' && <Icon name="login" />}
          </button>
        </form>)}
        {screen.codes.length > 0 && <><p>{t('Store these codes privately. Each works once.')}</p>
          <ul className="auth-codes">{screen.codes.map(code => <li key={code}><code>{code}</code></li>)}</ul></>}
        {(manual || screen.links.length > 0) && <div className="auth-links">
          {manual && <a id="reset-manual-entry" href={manual.url}>{manual.label}</a>}
          {screen.links.map(link => <a key={link.label} className={link.button ? 'auth-button' : undefined} href={link.url}>{link.label}</a>)}
        </div>}
      </div>
    </main>
  </>

  return <div className="flint-guest-outlet">
    {Layout ? <Layout>{content}</Layout> : <div className="auth-page">{content}</div>}
  </div>
}
