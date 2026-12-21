import { findObject, isObject, type JSONObject } from './json.js';
import type { MediaItem, Post } from './types.js';

const FACEBOOK_HOSTS = new Set(['facebook.com', 'www.facebook.com', 'm.facebook.com', 'web.facebook.com', 'mbasic.facebook.com']);

// Paths of the Facebook pages that show one post, video or reel. Other pages,
// such as profiles, are refused before the browser opens anything.
const FACEBOOK_POST_PATHS = [
  /^\/share\/(?:[prv]\/)?[A-Za-z0-9_-]+\/?$/, // share links from the app
  /^\/reel\/\d+\/?$/,
  /^\/watch\/?$/, // with ?v=<id>
  /^\/(?:story|permalink|photo)\.php$/, // with ?story_fbid= or ?fbid=
  /^\/photo\/?$/, // with ?fbid=
  /^\/[^/]+\/posts\/[^/]+\/?$/,
  /^\/[^/]+\/videos\/(?:[^/]+\/)?\d+\/?$/,
  /^\/[^/]+\/photos\/[^?#]+$/,
  /^\/groups\/[^/]+\/(?:posts|permalink)\/\d+\/?$/,
];

// parseFacebookUrl checks a Facebook post, video, reel or share link and
// rebuilds it on www.facebook.com (fb.watch links stay on fb.watch), so the
// browser only ever opens a Facebook page. It returns null for anything else.
export function parseFacebookUrl(raw: string): string | null {
  let url: URL;
  try {
    url = new URL(raw);
  } catch {
    return null;
  }
  if (url.protocol !== 'https:' && url.protocol !== 'http:') return null;
  if (url.username || url.password || url.port) return null;
  const host = url.hostname.toLowerCase();
  if (host === 'fb.watch') {
    return /^\/[A-Za-z0-9_-]+\/?$/.test(url.pathname) ? `https://fb.watch${url.pathname}` : null;
  }
  if (!FACEBOOK_HOSTS.has(host)) return null;
  if (!FACEBOOK_POST_PATHS.some((pattern) => pattern.test(url.pathname))) return null;
  return `https://www.facebook.com${url.pathname}${url.search}`;
}

// findStory returns the post a Facebook page is about, out of everything the
// page loaded (embedded JSON and GraphQL responses). The page also holds
// related posts, recent posts and suggested reels; those sit under other keys,
// so each kind of page is recognised by where its own post is:
//   - a post page:  data.node_v2, a Story;
//   - a reel page:  data.video.creation_story, with the reel's video;
//   - a video page: data.video.story with the video, and the text in a
//     separate data object whose id is the video's id;
//   - a photo page: data.currMedia, and the text in a separate data object
//     whose id is the photo's. The page also loads the next photo of the
//     album, so photoId (the fbid of the page URL) picks the right one.
export function findStory(documents: unknown[], photoId?: string): JSONObject | null {
  for (const document of documents) {
    const holder = findObject(document, (o) => isObject(o.node_v2) && o.node_v2.__typename === 'Story');
    if (holder) return holder.node_v2 as JSONObject;
  }
  for (const document of documents) {
    const holder = findObject(document, (o) => isObject(o.video) && isObject(o.video.creation_story));
    if (holder) return (holder.video as JSONObject).creation_story as JSONObject;
  }
  for (const document of documents) {
    const holder = findObject(document, (o) => isObject(o.video) && isObject(o.video.story) && typeof o.video.id === 'string');
    if (!holder) continue;
    const video = holder.video as JSONObject;
    const story = { ...(video.story as JSONObject) };
    for (const other of documents) {
      const texts = findObject(other, (o) => o.id === video.id && isObject(o.creation_story) && isObject(o.creation_story.message));
      if (texts) {
        story.message = (texts.creation_story as JSONObject).message;
        break;
      }
    }
    return story;
  }
  const photos = documents
    .map((document) => findObject(document, (o) => isObject(o.currMedia) && o.currMedia.__typename === 'Photo'))
    .filter((holder): holder is JSONObject => holder !== null)
    .map((holder) => holder.currMedia as JSONObject);
  const photo = photos.find((media) => media.id === photoId) ?? (photoId ? undefined : photos[0]);
  if (photo) {
    const story: JSONObject = { attachments: [{ media: photo }] };
    for (const document of documents) {
      const texts = findObject(document, (o) => o.id === photo.id && isObject(o.message) && typeof o.message.text === 'string');
      if (texts) {
        story.message = texts.message;
        break;
      }
    }
    return story;
  }
  return null;
}

function get(value: unknown, ...path: string[]): unknown {
  let current = value;
  for (const key of path) {
    if (!isObject(current)) return undefined;
    current = current[key];
  }
  return current;
}

function text(value: unknown): string | undefined {
  return typeof value === 'string' && value !== '' ? value : undefined;
}

function largestImage(media: JSONObject): string | undefined {
  let best: { uri: string; area: number } | undefined;
  for (const key of ['photo_image', 'viewer_image', 'image']) {
    const image = media[key];
    const uri = text(get(image, 'uri'));
    if (!uri) continue;
    const area = Number(get(image, 'width') ?? 0) * Number(get(image, 'height') ?? 0);
    if (!best || area > best.area) best = { uri, area };
  }
  return best?.uri;
}

// mediaItem gives a video's file, HD when there is one, or a photo in its
// largest size. Other attachments, such as link previews, give nothing.
function mediaItem(media: unknown): MediaItem | null {
  if (!isObject(media)) return null;
  const fields = isObject(media.videoDeliveryLegacyFields) ? media.videoDeliveryLegacyFields : media;
  const video = text(fields.browser_native_hd_url) ?? text(fields.browser_native_sd_url);
  if (video) return { type: 'video', url: video };
  if (media.__typename !== 'Photo') return null;
  const photo = largestImage(media);
  return photo ? { type: 'photo', url: photo } : null;
}

export function toPost(story: JSONObject): Post {
  const content = get(story, 'comet_sections', 'content', 'story');
  const message = text(get(story, 'message', 'text')) ?? text(get(content, 'message', 'text')) ?? '';
  const actors = story.actors ?? get(content, 'actors');
  const author = Array.isArray(actors) ? (text(get(actors[0], 'name')) ?? '') : '';

  const medias: unknown[] = [get(story, 'short_form_video_context', 'playback_video')];
  const attachments = story.attachments ?? get(content, 'attachments');
  for (const attachment of Array.isArray(attachments) ? attachments : []) {
    const inner = get(attachment, 'styles', 'attachment') ?? attachment;
    const nodes = get(inner, 'all_subattachments', 'nodes');
    if (Array.isArray(nodes) && nodes.length > 0) medias.push(...nodes.map((node) => get(node, 'media')));
    else medias.push(get(inner, 'media'));
  }

  const seen = new Set<string>();
  const items: MediaItem[] = [];
  for (const media of medias) {
    const item = mediaItem(media);
    if (item && !seen.has(item.url)) {
      seen.add(item.url);
      items.push(item);
    }
  }
  return { author, text: message, items };
}
