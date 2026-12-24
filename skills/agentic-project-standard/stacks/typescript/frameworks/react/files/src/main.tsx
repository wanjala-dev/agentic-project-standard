/**
 * Bootstrap: load the runtime configuration, compose the app, render it. The only file that touches the
 * document. Which adapter implements which port is decided in src/app/composition.ts.
 */
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';

import { App } from './app/App';
import { compose } from './app/composition';
import { loadRuntimeConfig } from './modules/shared_platform/config/runtimeConfig';
import { reportError } from './modules/shared_platform/telemetry/reportError';
import './styles.css';

const container = document.getElementById('root');
if (container === null) throw new Error('index.html has no #root element');
const root = createRoot(container);

try {
  const config = await loadRuntimeConfig();
  root.render(
    <StrictMode>
      <App services={compose(config)} demo={config.apiBaseUrl === ''} />
    </StrictMode>,
  );
} catch (cause) {
  // Without its configuration the app doesn't know where its API is: say so instead of rendering a broken page.
  reportError(cause);
  root.render(
    <p role="alert">The app could not start: its configuration did not load. Reload to try again.</p>,
  );
}
