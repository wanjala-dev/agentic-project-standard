// @vitest-environment jsdom
// The composed app, as main.tsx renders it.
import { describe, expect, it, vi } from 'vitest';

import { render, screen } from '../../../tests/dom';
import { App } from '../App';
import { compose } from '../composition';

describe('the app', () => {
  it('runs on in-memory adapters when no API is configured, and says so', async () => {
    render(<App services={compose({ apiBaseUrl: '' })} demo />);
    expect(screen.getByRole('status').textContent).toContain('Demo mode');
    expect(await screen.findByText('No notes yet.')).toBeDefined();
  });

  it('calls the API when one is configured, and shows when it cannot be reached', async () => {
    const reported = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    render(<App services={compose({ apiBaseUrl: '/api' })} demo={false} />);
    expect((await screen.findByRole('alert')).textContent).toContain('unavailable'); // tests refuse the network
    expect(screen.queryByRole('status')).toBeNull();
    expect(reported).toHaveBeenCalled();
  });
});
