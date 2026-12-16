export interface MediaItem {
  type: 'photo' | 'video';
  url: string;
}

// Post is what every extractor returns and the service sends as JSON.
export interface Post {
  author: string;
  text: string;
  items: MediaItem[];
}

export type Extractor = (url: string) => Promise<Post>;
