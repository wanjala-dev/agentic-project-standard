/** For tests that render components. Such a test file starts with `// @vitest-environment jsdom`. */
import { cleanup } from '@testing-library/react';
import { afterEach } from 'vitest';

afterEach(cleanup);

export { render, screen } from '@testing-library/react';
export { default as userEvent } from '@testing-library/user-event';
