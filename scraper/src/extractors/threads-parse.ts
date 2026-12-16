import type { MediaItem, Post } from './types.js';

const HOST_PATTERN = /^(?:www\.)?threads\.(?:com|net)$/i;
const POST_PATH_PATTERN = /^\/@([A-Za-z0-9._]+)\/post\/([A-Za-z0-9_-]+)\/?$/;

export interface ThreadsTarget {
  // url is rebuilt from the parts it was checked against, so the browser only
  // ever opens a threads.com post page, whatever else the link contained.
  url: string;
  code: string;
}

export function parseThreadsUrl(raw: string): ThreadsTarget | null {
  let url: URL;
  try {
    url = new URL(raw);
  } catch {
    return null;
  }
  if (url.protocol !== 'https:' && url.protocol !== 'http:') return null;
  if (url.username || url.password || url.port || !HOST_PATTERN.test(url.hostname)) return null;
  const match = POST_PATH_PATTERN.exec(url.pathname);
  if (!match) return null;
  return { url: `https://www.threads.com/@${match[1]}/post/${match[2]}`, code: match[2] };
}

// RawMedia is the part of Threads' post object the parser reads. A post and
// each item of its carousel have the same media fields.
interface RawMedia {
  media_type?: number;
  image_versions2?: { candidates?: Array<{ url?: string; width?: number; height?: number }> | null } | null;
  video_versions?: Array<{ url?: string }> | null;
  carousel_media?: RawMedia[] | null;
}

interface RawPost extends RawMedia {
  code: string;
  user?: { username?: string } | null;
  caption?: { text?: string } | null;
}

// findPost returns the post object with the given code anywhere inside data,
// as the page embeds it or a GraphQL response returns it. The page also holds
// other posts, such as replies and suggestions, so the code must match.
export function findPost(data: unknown, code: string): RawPost | null {
  const stack: unknown[] = [data];
  while (stack.length > 0) {
    const value = stack.pop();
    if (Array.isArray(value)) {
      stack.push(...value);
    } else if (value && typeof value === 'object') {
      const record = value as Record<string, unknown>;
      if (record.code === code && 'media_type' in record) return record as unknown as RawPost;
      stack.push(...Object.values(record));
    }
  }
  return null;
}

// parseJSON reads a JSON body, dropping the "for (;;);" guard Meta sometimes
// puts in front.
export function parseJSON(text: string): unknown {
  return JSON.parse(text.replace(/^for \(;;\);/, ''));
}

function largestImage(media: RawMedia): string | undefined {
  let best: { url?: string; width?: number; height?: number } | undefined;
  for (const candidate of media.image_versions2?.candidates ?? []) {
    const area = (candidate.width ?? 0) * (candidate.height ?? 0);
    if (candidate.url && (!best || area > (best.width ?? 0) * (best.height ?? 0))) best = candidate;
  }
  return best?.url;
}

// mediaItem gives a video's file, or else the photo in its largest size. A
// video also has images, but those are only its preview frames.
function mediaItem(media: RawMedia): MediaItem | null {
  const video = media.video_versions?.find((version) => version.url)?.url;
  if (video) return { type: 'video', url: video };
  const photo = largestImage(media);
  return photo ? { type: 'photo', url: photo } : null;
}

export function toPost(raw: RawPost): Post {
  const sources = raw.carousel_media?.length ? raw.carousel_media : [raw];
  return {
    author: raw.user?.username ?? '',
    text: raw.caption?.text ?? '',
    items: sources.map(mediaItem).filter((item): item is MediaItem => item !== null),
  };
}
