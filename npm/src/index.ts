/**
 * The browser entry point. `explain`, `load` and `close` use one decoder per page that loads
 * the package's own assets. `createBtcHrt` makes another, for example one that loads from
 * `public/` with a `baseUrl`.
 */
import { openBrowserModule, type BrowserLoadOptions } from './browser.ts';
import { createDecoder, type Decoder } from './decoder.ts';

export * from './shared.ts';
export { openBrowserModule, type BrowserLoadOptions } from './browser.ts';

/** Creates a browser decoder. It loads nothing until the first call. */
export function createBtcHrt(options: BrowserLoadOptions = {}): Decoder {
  return createDecoder(() => openBrowserModule(options));
}

const page = createBtcHrt();

/** Decodes one input with the page's shared decoder, loading it on first use. */
export const explain: Decoder['explain'] = (input, options) => page.explain(input, options);

/** Loads the page's shared decoder, or returns it. */
export const load: Decoder['load'] = () => page.load();

/** Closes the page's shared decoder. The next call loads it again. */
export const close: Decoder['close'] = () => page.close();
