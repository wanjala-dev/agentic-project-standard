/** The application shell: layout, and the screens of each module with the services they need. */
import { NotesPage } from '../modules/notes';

import type { Services } from './composition';

export function App({ services, demo }: { readonly services: Services; readonly demo: boolean }) {
  return (
    <main>
      <h1>Notes</h1>
      {demo && (
        <p className="banner" role="status">
          Demo mode: no API is configured, so notes are kept in memory and are lost on reload. Set
          API_BASE_URL to use an API.
        </p>
      )}
      <NotesPage service={services.notes} />
    </main>
  );
}
