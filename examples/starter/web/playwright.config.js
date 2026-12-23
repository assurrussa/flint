import { randomBytes } from 'node:crypto';
import { defineConfig } from '@playwright/test';

const host = '127.0.0.1';
const docs = process.env.FLINT_TEST_DOCS === '1';
const preferences = process.env.FLINT_TEST_PREFERENCES === '1';
const posts = process.env.FLINT_TEST_POSTS === '1';
const relations = process.env.FLINT_TEST_RELATIONS === '1';
const wizard = process.env.FLINT_TEST_WIZARD;
const modelFields = process.env.FLINT_TEST_MODEL_FIELDS === '1';
const inspector = process.env.FLINT_TEST_INSPECTOR === '1';
const orders = process.env.FLINT_TEST_ORDERS === '1';
const sections = process.env.FLINT_TEST_SECTIONS;
// The compatibility matrix loads a stock dist without custom SDK extensions.
const stockDist = process.env.FLINT_TEST_STOCK_DIST;
const actionForms = process.env.FLINT_TEST_ACTION_FORMS;
const batchEdit = process.env.FLINT_TEST_BATCH_EDIT;
const staffProfiles = process.env.FLINT_TEST_STAFF_PROFILES === '1';
const treePicker = process.env.FLINT_TEST_TREE_PICKER === '1';
const gallery = process.env.FLINT_TEST_GALLERY === '1';
const actions = process.env.FLINT_TEST_ACTIONS === '1';
const imports = process.env.FLINT_TEST_IMPORTS === '1';
const commands = process.env.FLINT_TEST_MCP_COMMANDS === '1';
const operations = commands || process.env.FLINT_TEST_OPERATIONS === '1';
const mcp = commands || process.env.FLINT_TEST_MCP === '1';
const remote = process.env.FLINT_TEST_MCP_REMOTE === '1';
// The remote-client screens are tested against local fixtures only. Prevent
// both Chromium and the Starter from contacting the example OAuth endpoints.
const localOnly = { server: 'http://127.0.0.1:9', bypass: '127.0.0.1,localhost' };
const remoteProposals = remote && process.env.FLINT_TEST_MCP_REMOTE_PROPOSALS === '1';
const proposals = commands || mcp && process.env.FLINT_TEST_MCP_PROPOSALS === '1';
const adminDirectory = !!wizard || modelFields || inspector || posts || mcp || remote || operations || actions || imports || orders || !!sections || !!actionForms || !!batchEdit || staffProfiles || treePicker || gallery || relations || process.env.FLINT_TEST_ADMIN_DIRECTORY === '1';
const monitoring = process.env.FLINT_TEST_MONITORING === '1';
const messages = process.env.FLINT_TEST_MESSAGES === '1';
const profiles = process.env.FLINT_TEST_ADMIN_PROFILES === '1';
const profileEditor = docs || process.env.FLINT_TEST_PROFILE_EDITOR === '1';
const appearanceOnly = process.env.FLINT_TEST_APPEARANCE_ONLY === '1';
const skipAppearance = process.env.FLINT_TEST_SKIP_APPEARANCE === '1';
const bundleProfile = ['1', 'baseline'].includes(process.env.FLINT_TEST_BUNDLE_PROFILE);
const independent = bundleProfile || docs || messages || monitoring || adminDirectory || process.env.FLINT_TEST_INDEPENDENT_AUTH === '1';
if (independent && !process.env.FLINT_TEST_SETUP_TOKEN) {
  process.env.FLINT_TEST_SETUP_TOKEN = randomBytes(32).toString('hex');
}
const reactPort = Number(process.env.FLINT_REACT_PORT ?? 17701);
const vuePort = Number(process.env.FLINT_VUE_PORT ?? 17702);
const targets = [
  { name: 'react', client: '', port: reactPort },
  { name: 'vue', client: 'vue', port: vuePort },
];
const requestedClients = process.env.FLINT_TEST_CLIENTS
  ? process.env.FLINT_TEST_CLIENTS.split(',').map(v => v.trim()).filter(Boolean)
  : null;
if (requestedClients) {
  if (requestedClients.length === 0 || requestedClients.some(c => c !== 'react' && c !== 'vue')) {
    throw new Error('FLINT_TEST_CLIENTS must list react and/or vue');
  }
  for (let i = targets.length - 1; i >= 0; i--) {
    if (!requestedClients.includes(targets[i].name)) targets.splice(i, 1);
  }
}

if (process.env.FLINT_TEST_CUSTOM_FIELDDIR) {
  if (sections) throw new Error('Run section tests with both embedded clients');
  const client = process.env.FLINT_TEST_CUSTOM_CLIENT ?? 'vue';
  targets.splice(0, targets.length, {
    name: `custom-${client}`,
    client,
    port: Number(process.env.FLINT_CUSTOM_VUE_PORT ?? 17703),
    directory: process.env.FLINT_TEST_CUSTOM_FIELDDIR,
  });
}

// Validate both clients before either can migrate. Pass only fixture names to the server.
if (actionForms && !process.env.FLINT_TEST_CUSTOM_FIELDDIR) throw new Error('Action forms require a packaged client');
if (batchEdit && !process.env.FLINT_TEST_CUSTOM_FIELDDIR) throw new Error('Batch edit requires a packaged client');
const engine = actionForms || batchEdit || sections;
if (engine && engine !== 'sqlite') {
  if (!['postgres', 'mysql'].includes(engine)) throw new Error('Unsupported browser test database');
  const group = actionForms ? 'ACTION_FORMS' : batchEdit ? 'BATCH_EDIT' : 'SECTIONS';
  const names = new Set();
  const validationClients = requestedClients ?? ['react', 'vue'];
  for (const client of validationClients) {
    const key = `FLINT_TEST_${group}_${client.toUpperCase()}_${engine.toUpperCase()}_URL`;
    const url = URL.canParse(process.env[key]) && new URL(process.env[key]);
    const schemes = engine === 'postgres' ? ['postgres:', 'postgresql:'] : ['mysql:'];
    if (!url || !schemes.includes(url.protocol) || !/^\/[\w-]+$/.test(url.pathname)) {
      throw new Error(`Set ${key} to a disposable ${engine} database`);
    }
    if (names.has(url.pathname)) throw new Error('Use different browser database names for React and Vue');
    names.add(url.pathname);
    const target = targets.find(item => (item.client || item.name) === client);
    if (target) target.sqlFixture = key;
  }
  if (targets.some(target => !target.sqlFixture)) throw new Error('Missing browser database fixture');
}

// Every profile except the cross-host appearance check uses a separate server
// and database per client. Keep each project serial while running React and Vue
// concurrently. Multi-tab section conflict scenarios stay sequential.
const defaultSuite = !bundleProfile && !actionForms && !batchEdit && !staffProfiles && !treePicker && !gallery &&
  !sections && !docs && !profileEditor && !preferences && !messages && !monitoring && !relations && !actions &&
  !imports && !commands && !operations && !remote && !mcp && !wizard && !modelFields && !inspector && !orders &&
  !posts && !adminDirectory && !independent && !profiles && !appearanceOnly;
const parallelClients = !sections && !docs && !bundleProfile && !stockDist && !appearanceOnly &&
  !(defaultSuite && !skipAppearance) &&
  !Object.keys(process.env).some(key => key.startsWith('FLINT_TEST_') && key.includes('SCREENSHOT')) &&
  process.env.FLINT_TEST_SERIAL !== '1';

// Playwright empties outputDir on startup. Concurrent profiles must not
// remove each other's failure traces or .last-run.json.
const stage = process.env.FLINT_CHECK_PROFILE;
if (stage && !/^[A-Za-z0-9_-]+$/.test(stage)) throw new Error('Invalid browser profile');

export default defineConfig({
  ...(stage && {outputDir: `./test-results/${stage}`}),
  testDir: './tests',
  ...(bundleProfile ? {testMatch: '**/bundle-profile.spec.js'} :
    appearanceOnly ? {testMatch: '**/appearance.spec.js'} :
    actionForms ? {testMatch: '**/action-forms.spec.js'} :
    batchEdit ? {testMatch: '**/batch-edit.spec.js'} :
    staffProfiles ? {testMatch: '**/staff-profiles.spec.js'} :
    treePicker ? {testMatch: '**/tree-picker.spec.js'} :
    gallery ? {testMatch: '**/gallery.spec.js'} :
    sections ? {testMatch: ['**/sections.spec.js', '**/slug.spec.js']} : docs ? {testMatch: '**/screenshots.spec.js'} :
    profileEditor ? {testMatch: '**/profile-editor.spec.js'} :
    preferences ? {testMatch: '**/notification-preferences.spec.js'} :
    messages ? {testMatch: ['**/richtext.spec.js', '**/richtext_media.spec.js']} : monitoring ? {testMatch: '**/monitoring.spec.js'} :
    relations ? {testMatch: ['**/relation-manager.spec.js', '**/collections.spec.js']} :
    actions ? {testMatch: ['**/actions.spec.js', '**/exports.spec.js', '**/history.spec.js']} :
    imports ? {testMatch: '**/imports.spec.js'} :
    commands ? {testMatch: '**/mcp-commands.spec.js'} :
    operations ? {testMatch: '**/operations.spec.js'} :
    remote ? {testMatch: remoteProposals ? '**/mcp-proposals.spec.js' : '**/mcp-clients.spec.js'} :
    mcp ? {testMatch: proposals ? '**/mcp-proposals.spec.js' : '**/mcp.spec.js'} :
    wizard ? {testMatch: '**/wizard.spec.js'} :
    modelFields ? {testMatch: '**/model-fields.spec.js'} :
    inspector ? {testMatch: '**/inspector.spec.js'} :
    orders ? {testMatch: '**/orders.spec.js'} :
    posts ? {testMatch: '**/posts.spec.js'} :
    adminDirectory ? {testMatch: '**/administrator-directory.spec.js'} : independent
    ? {testMatch: '**/accounts.spec.js'} : profiles ? {testMatch: '**/admin-profile.spec.js'} : {
      testIgnore: [...(skipAppearance ? ['**/appearance.spec.js'] : []), '**/minimal.spec.js', '**/bundle-profile.spec.js', '**/screenshots.spec.js', '**/profile-editor.spec.js', '**/accounts.spec.js', '**/administrator-directory.spec.js', '**/posts.spec.js', '**/relation-manager.spec.js', '**/monitoring.spec.js',
        '**/collections.spec.js', '**/actions.spec.js', '**/action-forms.spec.js', '**/batch-edit.spec.js', '**/staff-profiles.spec.js', '**/tree-picker.spec.js', '**/gallery.spec.js', '**/exports.spec.js', '**/history.spec.js', '**/imports.spec.js', '**/orders.spec.js', '**/inspector.spec.js', '**/model-fields.spec.js', '**/wizard.spec.js', '**/sections.spec.js',
        '**/operations.spec.js', '**/mcp*.spec.js', '**/richtext.spec.js', '**/richtext_media.spec.js', '**/admin-profile.spec.js', '**/slug.spec.js'],
    }),
  fullyParallel: false,
  timeout: 30_000,
  workers: parallelClients ? targets.length : 1,
  projects: targets.map(({name, port}) => ({
    name,
    workers: 1,
    use: {baseURL: `http://${host}:${port}`, ...(remote && { proxy: localOnly })},
  })),
  webServer: targets.map(({port, client, directory, sqlFixture}) => ({
    command: './web/test-server.sh',
    cwd: '..',
    url: `http://${host}:${port}/login`,
    timeout: 120_000,
    gracefulShutdown: { signal: "SIGTERM", timeout: 5_000 },
    env: {
      APP_ENV: 'local',
      BCRYPT_ROUNDS: '4',
      FLINT_DEMO_AI: String((!!sections && process.env.FLINT_TEST_MANUAL_TRANSLATIONS !== '1') || posts),
      FLINT_TEST_NAME_TRANSLATION: sections && process.env.FLINT_TEST_MANUAL_TRANSLATIONS === '1'
        ? process.env.FLINT_TEST_TRANSLATION_RULE ?? 'fallback' : '',
      ...(sections && { FLINT_DEMO_AUDIT: 'true' }),
      APP_KEY: `base64:${randomBytes(32).toString('base64')}`,
      APP_URL: `http://${host}:${port}`,
      FLINT_TEST_PORT: String(port),
      FLINT_MODEL_FIELDS: String(modelFields),
      FLINT_DEMO_VENUES: 'true',
      FLINT_DEMO_VENUE_DRAFTS: String(wizard === 'draft'),
      FLINT_SQL_INSPECTOR: inspector ? 'auto' : 'off',
      FLINT_TELEMETRY: process.env.FLINT_TEST_TELEMETRY ?? 'off',
      FLINT_TELEMETRY_IMPORTS: 'true',
      FLINT_TELEMETRY_CONNECTION: '',
      FLINT_PROMETHEUS_DIR: process.env.FLINT_TEST_METRICS_DIR
        ? process.env.FLINT_TEST_METRICS_DIR + '/' + (client || 'react')
        : '',
      FLINT_TEST_SQL_FIXTURE: sqlFixture ?? '',
      FLINT_TEST_ACTION_DESKS: String(!!actionForms),
      FLINT_TEST_BATCH_EDIT_APP: String(!!batchEdit),
      FLINT_TEST_STAFF_PROFILES_APP: String(staffProfiles),
      FLINT_TEST_TREE_PICKER_APP: String(treePicker),
      FLINT_TEST_GALLERY_APP: String(gallery),
      ...(engine && { FLINT_DEMO_CATALOG: 'true', FLINT_DEMO_PRODUCT_UPLOADS: 'true', FLINT_STARTER_VIDEO: 'false' }),
      FLINT_MCP: String(mcp),
      ...(commands && { FLINT_MCP_COMMANDS: 'true' }),
      FLINT_MCP_PROPOSALS: String(proposals),
      FLINT_MCP_REMOTE: String(remote),
      FLINT_MCP_REMOTE_PROPOSALS: String(remoteProposals),
      ...(remote && {
        HTTP_PROXY: localOnly.server, HTTPS_PROXY: localOnly.server, NO_PROXY: localOnly.bypass,
        FLINT_MCP_REMOTE_URL: 'https://panel.example.test/mcp',
        FLINT_MCP_REMOTE_ISSUER: 'https://auth.example.test',
        FLINT_MCP_REMOTE_CLIENT_ID: 'inventory',
        FLINT_MCP_REMOTE_INTROSPECTION_URL: 'https://auth.example.test/introspect',
        FLINT_MCP_REMOTE_INTROSPECTION_CLIENT_ID: 'panel',
        FLINT_MCP_REMOTE_INTROSPECTION_CLIENT_SECRET: 'introspection-fixture',
        FLINT_MCP_REMOTE_ACCOUNTS: '{"1":"oauth-subject-fixture"}',
      }),
      ...((proposals || remoteProposals) && { FLINT_DEMO_AUDIT: 'true' }),
      ...((mcp || remote) && { FLINT_DEMO_CATALOG: 'true', FLINT_STARTER_VIDEO: 'false' }),
      FLINT_BACKGROUND_OPERATIONS: operations ? 'auto' : 'false',
      ...(operations && {
        FLINT_TEST_OPERATIONS: '1', FLINT_STARTER_VIDEO: 'false',
        FLINT_DEMO_CATALOG: 'true', FLINT_DEMO_AUDIT: 'true', FILESYSTEM_DISK: 'local',
        QUEUE_CONNECTION: 'database', DB_QUEUE_CONNECTION: '',
      }),
      FLINT_MONITOR_DEMO: monitoring ? 'true' : 'false',
      ...(monitoring && {
        FLINT_BASE_PATH: process.env.FLINT_TEST_MONITOR_BASE ?? '/admin',
        FLINT_STARTER_VIDEO: 'false',
        QUEUE_CONNECTION: 'database', WORKFLOW_STORE: 'database', DB_QUEUE_CONNECTION: '', DB_WORKFLOW_CONNECTION: '',
      }),
      FLINT_CLIENT: client,
      FLINT_INDEPENDENT_AUTH: String(independent),
      FLINT_DEMO_LAZY_ORDERS: String(orders),
      FLINT_DEMO_MESSAGES: messages ? 'true' : 'false',
      FLINT_DEMO_POSTS: String(posts || commands),
      FLINT_DEMO_ADMIN_PROFILES: String(profiles && !independent),
      FLINT_DEMO_PROFILE_EDITOR: String(profileEditor),
      ...(docs && { FLINT_DEMO_CATALOG: 'true', FLINT_DEMO_PRODUCT_UPLOADS: 'true', FLINT_STARTER_VIDEO: 'true' }),
      ...(profileEditor && { FLINT_BASE_PATH: '/panel' }),
      ...(independent && {
        FLINT_ACCESS: 'true',
        FIRST_ADMIN_SETUP_TOKEN: process.env.FLINT_TEST_SETUP_TOKEN,
      }),
      ...((adminDirectory || (profileEditor && independent)) && {
        FLINT_BASE_PATH: '/panel', FLINT_TEST_ADMIN_DIRECTORY: '1',
      }),
      FLINT_CLIENT_DIR: directory ?? stockDist ?? '',
      FLINT_CUSTOM_FIELD: directory && !bundleProfile && !actionForms && !batchEdit && !staffProfiles && !treePicker && !gallery ? 'true' : 'false',
      FLINT_TEST_CUSTOM_SIDEBAR: directory && !bundleProfile && !actionForms && !batchEdit && !staffProfiles && !treePicker && !gallery ? 'true' : 'false',
      SESSION_DRIVER: 'database',
      LOG_LEVEL: 'error',
    },
  })),
});
