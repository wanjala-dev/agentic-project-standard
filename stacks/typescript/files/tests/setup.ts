/**
 * Suite-wide safety rails.
 * 1. Keyless: credentials for paid/live services are scrubbed before any test runs.
 * 2. No live network: global fetch refuses outbound calls. Tests that need HTTP inject a fake.
 */
export const LIVE_CREDENTIAL_PREFIXES = [
  'OPENAI_',
  'ANTHROPIC_',
  'AWS_ACCESS_KEY',
  'AWS_SECRET',
  'AWS_SESSION_TOKEN',
  'STRIPE_',
  'SENDGRID_',
  'GITHUB_TOKEN',
] as const;

for (const key of Object.keys(process.env)) {
  if (LIVE_CREDENTIAL_PREFIXES.some((prefix) => key.startsWith(prefix))) {
    // eslint-disable-next-line @typescript-eslint/no-dynamic-delete -- scrubbing env is the point
    delete process.env[key];
  }
}

globalThis.fetch = (input: string | URL | Request): Promise<Response> => {
  const url = input instanceof Request ? input.url : input.toString();
  return Promise.reject(new Error(`Live network call refused in tests: ${url}`));
};
