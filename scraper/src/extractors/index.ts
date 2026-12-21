import { fetchFacebookPost } from './facebook.js';
import { fetchThreadsPost } from './threads.js';
import type { Extractor } from './types.js';

// extractors maps a service path (GET /<name>?url=...) to its extractor. A new
// site gets its own file and an entry here.
export const extractors: Record<string, Extractor> = {
  threads: fetchThreadsPost,
  facebook: fetchFacebookPost,
};
