import { createInertiaApp } from '@inertiajs/react';
import { createElement as h } from 'react';
import { createRoot } from 'react-dom/client';

function Home({ signedIn }) {
  return h('main', null,
    h('h1', null, 'Flint example host'),
    h('a', { href: '/admin/categories' }, 'Open Flint admin'),
    signedIn ? null : h('p', null, h('a', { href: '/login' }, 'Sign in')),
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
