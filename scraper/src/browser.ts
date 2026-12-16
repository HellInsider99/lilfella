import { chromium, type Browser, type Page } from 'playwright';

// Pages open at the same time. Each is a whole browser tab, so this caps the
// memory the service uses and the request rate Threads sees.
const MAX_PAGES = 2;

// Resources the post data doesn't need. Skipping them makes pages load faster.
const BLOCKED_RESOURCES = new Set(['font', 'image', 'media', 'stylesheet']);

let browserPromise: Promise<Browser> | null = null;

// getBrowser starts Chromium on first use and keeps it running between
// requests. If it crashes, the next request starts a new one.
function getBrowser(): Promise<Browser> {
  if (!browserPromise) {
    const launching = chromium.launch({ args: ['--disable-dev-shm-usage'] });
    browserPromise = launching;
    launching.then(
      (browser) => browser.on('disconnected', () => {
        if (browserPromise === launching) browserPromise = null;
      }),
      () => {
        if (browserPromise === launching) browserPromise = null;
      },
    );
  }
  return browserPromise;
}

let openPages = 0;
const waiting: Array<() => void> = [];

async function acquirePage(): Promise<void> {
  if (openPages < MAX_PAGES) {
    openPages++;
    return;
  }
  // The slot is handed over directly by releasePage, so openPages stays the same.
  await new Promise<void>((resolve) => waiting.push(resolve));
}

function releasePage(): void {
  const next = waiting.shift();
  if (next) next();
  else openPages--;
}

// withPage runs fn on a new tab in its own logged-out context, waiting for a
// free slot first, and closes the context afterwards.
export async function withPage<T>(fn: (page: Page) => Promise<T>): Promise<T> {
  await acquirePage();
  try {
    const browser = await getBrowser();
    const context = await browser.newContext({ locale: 'en-US' });
    try {
      const page = await context.newPage();
      await page.route('**/*', (route) =>
        BLOCKED_RESOURCES.has(route.request().resourceType()) ? route.abort() : route.continue(),
      );
      return await fn(page);
    } finally {
      await context.close().catch(() => {});
    }
  } finally {
    releasePage();
  }
}

export async function closeBrowser(): Promise<void> {
  const pending = browserPromise;
  browserPromise = null;
  if (pending) await (await pending.catch(() => null))?.close();
}
