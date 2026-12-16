import http from 'node:http';
import { closeBrowser } from './browser.js';
import { errorStatus, ScrapeError } from './errors.js';
import { extractors } from './extractors/index.js';
import type { Post } from './extractors/types.js';

const PORT = Number(process.env.PORT ?? 3000);
// Media links in a post stay valid for days, so a post sent again soon (in
// several chats, say) is answered from memory without opening the page again.
const CACHE_TTL_MS = 10 * 60_000;
const CACHE_MAX_ENTRIES = 200;

const cache = new Map<string, { post: Post; expires: number }>();
const inFlight = new Map<string, Promise<Post>>();

async function getPost(name: string, url: string): Promise<Post> {
  const key = `${name} ${url}`;
  const cached = cache.get(key);
  if (cached && cached.expires > Date.now()) return cached.post;
  cache.delete(key);

  let pending = inFlight.get(key);
  if (!pending) {
    pending = extractors[name](url).finally(() => inFlight.delete(key));
    inFlight.set(key, pending);
  }
  const post = await pending;
  if (cache.size >= CACHE_MAX_ENTRIES) cache.delete(cache.keys().next().value!);
  cache.set(key, { post, expires: Date.now() + CACHE_TTL_MS });
  return post;
}

function send(response: http.ServerResponse, status: number, body: unknown): void {
  response.writeHead(status, { 'Content-Type': 'application/json; charset=utf-8' });
  response.end(JSON.stringify(body));
}

const server = http.createServer(async (request, response) => {
  const requestUrl = new URL(request.url ?? '/', 'http://localhost');
  if (request.method !== 'GET') return send(response, 405, { error: 'method_not_allowed' });
  if (requestUrl.pathname === '/health') return send(response, 200, { ok: true });

  const name = requestUrl.pathname.slice(1);
  if (!Object.hasOwn(extractors, name)) return send(response, 404, { error: 'unknown_extractor' });

  const started = Date.now();
  try {
    const post = await getPost(name, requestUrl.searchParams.get('url') ?? '');
    console.log(`${name}: ok items=${post.items.length} has_text=${post.text !== ''} in ${Date.now() - started}ms`);
    send(response, 200, post);
  } catch (error) {
    const code = error instanceof ScrapeError ? error.code : 'internal';
    console.log(`${name}: ${code} in ${Date.now() - started}ms: ${error instanceof Error ? error.message : error}`);
    send(response, errorStatus[code], { error: code });
  }
});

server.listen(PORT, () => console.log(`scraper listening on :${PORT}`));

for (const signal of ['SIGINT', 'SIGTERM'] as const) {
  process.on(signal, () => {
    server.close();
    closeBrowser().finally(() => process.exit(0));
  });
}
