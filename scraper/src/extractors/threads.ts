import { errors as playwrightErrors } from 'playwright';
import { withPage } from '../browser.js';
import { ScrapeError } from '../errors.js';
import { parseJSON } from './json.js';
import { findPost, parseThreadsUrl, toPost } from './threads-parse.js';
import type { Post } from './types.js';

const NAVIGATION_TIMEOUT_MS = 20_000;
// How long to wait for the page's own GraphQL requests when the post was not
// in the first HTML.
const NETWORK_WAIT_MS = 6_000;
// The page Threads shows instead of a post that "isn't available to everyone".
const RESTRICTED_MARKER = 'BarcelonaGeoBlockedErrorRoot';

// fetchThreadsPost opens a public Threads post logged out and reads it from the
// data the page loads for itself: first the JSON embedded in the HTML, then the
// page's GraphQL responses.
export async function fetchThreadsPost(rawUrl: string): Promise<Post> {
  const target = parseThreadsUrl(rawUrl);
  if (!target) throw new ScrapeError('bad_url', 'not a Threads post link');

  return withPage(async (page) => {
    let resolveFromNetwork!: (post: NonNullable<ReturnType<typeof findPost>>) => void;
    const fromNetwork = new Promise<NonNullable<ReturnType<typeof findPost>>>((resolve) => {
      resolveFromNetwork = resolve;
    });
    page.on('response', async (response) => {
      if (!response.url().includes('/graphql')) return;
      try {
        const post = findPost(parseJSON(await response.text()), target.code);
        if (post) resolveFromNetwork(post);
      } catch {
        // Not JSON, or the page closed while reading it.
      }
    });

    let status: number | undefined;
    try {
      status = (await page.goto(target.url, { waitUntil: 'domcontentloaded', timeout: NAVIGATION_TIMEOUT_MS }))?.status();
    } catch (error) {
      if (error instanceof playwrightErrors.TimeoutError) throw new ScrapeError('timeout', 'post page did not load in time');
      throw error;
    }
    if (status === 404) throw new ScrapeError('not_found', 'post page returned 404');

    const scripts = await page.locator('script[type="application/json"]').allTextContents();
    for (const script of scripts) {
      if (!script.includes(target.code)) continue;
      try {
        const post = findPost(parseJSON(script), target.code);
        if (post) return toPost(post);
      } catch {
        // A script that isn't valid JSON.
      }
    }

    if (scripts.some((script) => script.includes(RESTRICTED_MARKER))) {
      throw new ScrapeError('restricted', "Threads doesn't show this post to logged-out visitors");
    }

    let timer: NodeJS.Timeout | undefined;
    const timeout = new Promise<null>((resolve) => {
      timer = setTimeout(() => resolve(null), NETWORK_WAIT_MS);
    });
    const post = await Promise.race([fromNetwork, timeout]);
    clearTimeout(timer);
    if (!post) throw new ScrapeError('not_found', 'post data not found on the page (deleted, private or behind a login wall)');
    return toPost(post);
  });
}
