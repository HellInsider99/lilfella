import { errors as playwrightErrors, type Page } from 'playwright';
import { withPage } from '../browser.js';
import { ScrapeError } from '../errors.js';
import { findStory, parseFacebookUrl, toPost } from './facebook-parse.js';
import { parseJSONLines } from './json.js';
import type { Post } from './types.js';

const NAVIGATION_TIMEOUT_MS = 20_000;
// How long to keep looking for the post after the page starts loading. Share
// links redirect inside the page, and posts can arrive in GraphQL responses
// after the first HTML.
const POST_WAIT_MS = 10_000;
const POLL_INTERVAL_MS = 500;

async function embeddedDocuments(page: Page): Promise<unknown[]> {
  try {
    const scripts = await page.locator('script[type="application/json"]').allTextContents();
    return scripts.flatMap(parseJSONLines);
  } catch {
    // The page navigated away while reading it, as share links do.
    return [];
  }
}

function isLoginPage(page: Page): boolean {
  const { hostname, pathname } = new URL(page.url());
  return hostname.endsWith('facebook.com') && /^\/(?:login|checkpoint)\b/.test(pathname);
}

// fetchFacebookPost opens a public Facebook post, video or reel logged out and
// reads it from the data the page loads for itself: the JSON embedded in the
// HTML and the page's GraphQL responses.
export async function fetchFacebookPost(rawUrl: string): Promise<Post> {
  const url = parseFacebookUrl(rawUrl);
  if (!url) throw new ScrapeError('bad_url', 'not a Facebook post, video or reel link');

  return withPage(async (page) => {
    const fromNetwork: unknown[] = [];
    page.on('response', async (response) => {
      if (!response.url().includes('/graphql')) return;
      try {
        fromNetwork.push(...parseJSONLines(await response.text()));
      } catch {
        // The page closed while reading it.
      }
    });

    try {
      await page.goto(url, { waitUntil: 'domcontentloaded', timeout: NAVIGATION_TIMEOUT_MS });
    } catch (error) {
      if (error instanceof playwrightErrors.TimeoutError) throw new ScrapeError('timeout', 'post page did not load in time');
      throw error;
    }

    const deadline = Date.now() + POST_WAIT_MS;
    for (;;) {
      if (isLoginPage(page)) throw new ScrapeError('login_required', 'Facebook redirected to its login page');
      const photoId = new URL(page.url()).searchParams.get('fbid') ?? undefined;
      const story = findStory([...(await embeddedDocuments(page)), ...fromNetwork], photoId);
      if (story) return toPost(story);
      if (Date.now() >= deadline) break;
      await page.waitForTimeout(POLL_INTERVAL_MS);
    }
    throw new ScrapeError('not_found', 'post data not found on the page (deleted, private, or only for logged-in visitors)');
  });
}
