/**
 * Where unexpected failures go. A use case turns a failure into a value the screen can show, and reports the
 * cause here so it isn't lost. Send it to your error tracker; the console is the starter's stand-in.
 */
export function reportError(cause: unknown): void {
  console.error(cause);
}
