import { createInertiaApp } from '@inertiajs/react';
import { createElement as h } from 'react';
import { createRoot } from 'react-dom/client';

function Home({ signedIn, panelURL, signInURL }) {
  return h('main', { className: 'host-home' },
    h('h1', null, 'Flint example host'),
    h('div', { className: 'host-options' },
      h('section', { className: 'host-card host-option host-option-featured' },
        h('h2', null, 'Flint admin'),
        h('p', null, 'Manage application data and administrator settings.'),
        h('a', { className: 'host-button host-button-primary', href: panelURL },
          'Open Flint admin', h('span', { 'aria-hidden': true }, '→'),
        ),
      ),
      h('section', { className: 'host-card host-option' },
        h('h2', null, 'Example application'),
        signedIn ? h('p', null, 'You are signed in to the example application.') : [
          h('p', { key: 'description' }, 'Use your application account to sign in.'),
          h('a', { key: 'login', className: 'host-button', href: signInURL },
            'Sign in', h('span', { 'aria-hidden': true }, '→'),
          ),
        ],
      ),
    ),
  );
}

createInertiaApp({
  resolve(name) {
    if (name === 'Host/Home') return Home;
    throw new Error(`Unknown application page: ${name}`);
  },
  setup({ el, App, props }) {
    createRoot(el).render(h(App, props));
  },
});
