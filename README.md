# Lilfella

A Telegram bot that matches tracks across Spotify, Deezer, YouTube Music, and Apple Music. It can also download media from supported X/Twitter, Bluesky, Instagram, Threads, Facebook, Reddit, YouTube Shorts, and TikTok links, including photo posts and carousels (sent as albums of up to 10, in post order). The Docker image includes yt-dlp, gallery-dl and ffmpeg. Threads and Facebook posts are read by a second service, `scraper` (see [Scraper (Threads and Facebook)](#scraper-threads-and-facebook)).

## Run with Docker Compose

1. Copy the example environment file and add your Telegram bot token:

   ```sh
   Copy-Item .env.example .env
   ```

   `TELEGRAM_BOT_TOKEN` is required. Spotify matching uses `SPOTIFY_CLIENT_ID` and `SPOTIFY_CLIENT_SECRET`, YouTube Music matching uses `YOUTUBE_API_KEY`. The Deezer and Apple Music integrations do not require API keys.

   To download media that requires Instagram login, export your logged-in Instagram cookies in Netscape `cookies.txt` format and save the file as `instagram-cookies.txt` next to `docker-compose.yml` on the server. The bot also accepts `reddit-cookies.txt` for Reddit. These files are ignored by Git and Docker builds and mounted read-only; they contain login credentials, so do not share them or commit them, and revoke the session if a file is exposed.

2. Build the image and start the bot:

   ```sh
   sudo docker compose up --build -d
   ```

   If you add or replace a cookies file while the bot is running, recreate the container to apply the mount:

   ```sh
   sudo docker compose up -d --force-recreate bot
   ```

3. View the bot logs:

   ```sh
   sudo docker compose logs -f bot
   ```

   This follows new log messages in real time. Press `Ctrl+C` to stop viewing logs; the bot keeps running. To show only the most recent 100 lines, use:

   ```sh
   sudo docker compose logs --tail=100 bot
   ```

## Useful commands

```sh
sudo docker compose ps                  # Show container status
sudo docker compose restart bot         # Restart the bot
sudo docker compose up --build -d       # Rebuild and restart after changes
sudo docker compose down                # Stop and remove the container
```

Logs are stored in the `bot-logs` Docker volume and remain available after `docker compose down`. Avoid `--volumes` if you want to keep them. To remove the container and its persisted logs, run:

```sh
sudo docker compose down --volumes
```

## Scraper (Threads and Facebook)

yt-dlp and gallery-dl can't read Threads or most Facebook posts, and Meta's APIs don't serve other people's posts. So the `scraper/` folder holds a small TypeScript service that reads public posts in headless Chromium (Playwright), logged out. It needs no account. Docker Compose builds and starts it next to the bot, with no published port: only the bot can reach it.

Each site has an extractor in `scraper/src/extractors/`: a `<site>.ts` file that loads the page and a `<site>-parse.ts` file that reads the post out of the page data. The bot asks `GET http://scraper:3000/<site>?url=<link>`, with `<site>` being `threads` or `facebook`.

### How it works

1. The bot sends the link to the scraper.
2. The scraper checks the link and rebuilds it on the site's main address, so the browser only ever opens a post page of that site. Other links, such as profiles, are refused.
3. It opens the page in a new, logged-out browser tab. Images, video, fonts and CSS are blocked: nothing needs to appear on screen, and the page loads faster without them.
4. It reads the post from the data the page loads for itself, not from what the page shows: the JSON the site embeds in the HTML, in `<script type="application/json">` tags, and the page's own GraphQL responses.
5. That data also holds other posts (replies, suggestions, related posts), so the scraper picks the one the link is about. Threads and Facebook mark it differently, as described below.
6. From that post it takes the author, the text and the media in post order: for a video the video file, for a photo the largest image, and for several the same for each.
7. It answers with JSON such as `{"author": "...", "text": "...", "items": [{"type": "photo", "url": "..."}]}`, or with an error code: `bad_url`, `not_found`, `restricted`, `login_required`, `timeout` or `internal`.
8. The bot downloads each file itself, but only from Meta's CDNs (`*.cdninstagram.com`, `*.fbcdn.net`). It converts WebP photos to JPEG, shrinks large videos to Telegram's limit and sends them with the text above.

Why it reads the data and not the page:

- **Stable:** Meta's CSS class names are generated and change often. The data field names (`caption`, `carousel_media`, `attachments`, `browser_native_hd_url`) change much less.
- **Better media:** the data lists every size of every image, and direct video files. The visible page shows sized-down previews, and its videos often play from `blob:` links that can't be downloaded.
- **Fast and testable:** nothing has to render. The parsing is plain functions over JSON, tested against saved real posts (`scraper/test/fixtures/`) without a browser.

### Threads

- Links: `threads.com/@user/post/CODE` and `threads.net/...`. Share links (`threads.com/share/…`) are plain redirects to a post. The bot follows them itself, accepting only Threads post or share links on the way.
- The post is the one whose `code` matches the link, found in the embedded JSON, or else in the GraphQL responses within 6 seconds.
- Age-restricted or sensitive posts show "This content isn't available to everyone" to logged-out visitors. The scraper log then says `restricted`; reading them would need a logged-in session.

### Facebook

- Links: share links from the app (`facebook.com/share/p/…`, `/share/r/…`, `/share/v/…`, `/share/…`), reels (`/reel/ID`), page and profile posts (`/NAME/posts/…`, `story.php`, `permalink.php`), videos (`/NAME/videos/…`, `/watch?v=`), photos (`/photo/?fbid=`, `photo.php`), group posts and `fb.watch` links, on `www.`, `m.` or `web.facebook.com`. The list is in both `downloader/visual/facebook.go` and `scraper/src/extractors/facebook-parse.ts`; change them together.
- Share links redirect inside the page, so the scraper opens them in the browser like any other link and keeps looking for the post for up to 10 seconds.
- Each kind of page keeps its post in a different place:
  - post: `data.node_v2`, with photos under `attachments`;
  - reel: `data.video.creation_story`, with the video under `short_form_video_context`;
  - video: `data.video.story`, with the text in another object with the same id;
  - photo: `data.currMedia`, with the text in another object with the same id. The page also loads the next photo of the album, so the scraper takes the one whose id is the `fbid` of the link.
- Videos are the HD file when there is one, else SD. Both have sound.
- Posts in private groups or with limited audiences, and anything Facebook shows only to logged-in visitors, fail with the usual error message. The scraper log then says `not_found`, or `login_required` if Facebook redirected to its login page.

### Running it

- It keeps one browser running, opens at most 2 posts at a time and remembers each post for 10 minutes. A post takes about 0.5–3.5 s; the same post again is instant.
- View its log with `sudo docker compose logs -f scraper`. Each request is one line with the site, the result and the time.
- When a site changes its page data, the bot answers its links with the error message, and the scraper log says `not_found`. The fix goes in that site's `-parse.ts` file.
- The scraper image is based on Microsoft's Playwright image, which already holds Node.js and the browsers. The server needs nothing besides Docker. The first build downloads about 2 GB, and the running browser uses a few hundred MB of memory.
- The image tag in `scraper/Dockerfile` must match the `playwright` version in `scraper/package.json`. Upgrade both together.
- To work on it locally: `cd scraper && npm install && npm test`. To run it outside Docker, also run `npx playwright install chromium` and `npm start`, and point the bot at it with `SCRAPER_URL` (default `http://localhost:3000`).

## Known quircs

### YouTube matches can miss tracks

When the bot looks for a Spotify, Deezer or Apple Music track on YouTube, it skips any video whose length differs from the track by more than 10 seconds. Official music videos often run 20–60 seconds longer than the album version because of intros and outros, so they are skipped. The bot then uses the next search result that fits, usually the plain audio upload. If none of the 10 search results fits, the reply has no YouTube Music link and no audio file.

If this happens too often, raise the tolerance for YouTube only (`durationToleranceMs` in `downloader/audio/matching.go` is shared with the Spotify and Deezer matching). Do not remove the check: without it, the bot links to the wrong video whenever a title matches.

### Instagram share links

Share links (`instagram.com/share/…`, also `/share/reel/…` and `/share/p/…`) are plain redirects to a post or reel. The bot follows them itself, accepting only Instagram post, reel or share links on the way. Instagram redirects simple clients but answers a full browser User-Agent with a page instead, so `shareClient` in `downloader/visual/share.go` must not pretend to be a browser. An invalid share link gets a page and no redirect, so the bot replies with the usual error message.

### Instagram photos with music

A single Instagram photo with music is sent as a video: the photo, with the part of the track the author selected, cut to 30 seconds (`instagramPhotoVideoMaxLength`). gallery-dl's own metadata only has Instagram's suggested start times, so the bot reads the selected part (`audio_asset_start_time_in_ms` and `overlap_duration_in_ms`) from the API response gallery-dl saves with `--write-pages`. A Telegram album cannot play a track over its pictures, so for a carousel the bot sends the album and then the selected part as a separate audio message. If the music is muted, missing or fails to download, the post is sent without it. The code is in `downloader/visual/instagram_music.go`.

### YouTube tracks that are nowhere else

Some versions are only on YouTube. For a YouTube link with no match on the other platforms, the bot still sends its audio, with only the YouTube Music link in the caption. Videos over 15 minutes (`YouTubeMaxSongDurationMs`), such as hour-long loops, get the "not found" reply instead.

### YouTube tracks blocked in the server's country

Labels release tracks per country, and what counts is where the server is, not the user. When yt-dlp says a video is not available, the bot searches YouTube for another upload of the same recording and sends that audio (`downloader/audio/youtube_alt.go`). The links in the caption stay the same. If there is no other upload, only the links are sent.

### Titles with a version label

The same recording can be "Clubbed to Death" on one platform and "Clubbed To Death (Kurayamino Variation)" on another. When the normal matching finds nothing, `FindVersionMatch` (`downloader/audio/version_match.go`) compares the titles without the label. The artist must match (possibly shortened, as "Robert D" for "Rob Dougan"), the lengths must be within 5 seconds, only one title may have a label ("from <film>" and "remastered" don't count), and labels such as "remix", "live" or "acoustic" are refused, as those are other recordings.

### Which YouTube links count as music

A YouTube video and a YouTube Music track share the same video IDs, so a song can be shared as a `youtube.com` link and any video can be opened on `music.youtube.com`. The bot treats `music.youtube.com` links as music. For `youtube.com/watch` and `youtu.be` links, it asks the YouTube API about the video and counts it as music when:

- YouTube generated it from a release (an "Artist - Topic" channel, or a description starting with "Provided to YouTube by"), or
- its category is Music and it runs 15 minutes or less.

Any other video is ignored in groups. In a private chat, the bot replies that it is a video, not a track. The uploader picks the category, so an occasional non-music video still gets through, and a music video uploaded under another category is missed. The rule is `YouTubeVideoIsMusic` in `downloader/audio/youtube_music.go`.

YouTube Music's video mode links to the track's music video, not to the audio track: a different video ID, usually on the artist's VEVO or own channel and titled "Artist - Title (Official Video)". For videos not on a Topic channel, `YouTubeVideoTrackName` drops "VEVO" from the channel name and splits the artist off the title, so the track can be found on the other platforms. The duration check still applies, so a music video with a long intro or outro is not matched (see [YouTube matches can miss tracks](#youtube-matches-can-miss-tracks)).

### Duplicated code

Several parts of the code are near-copies of each other. A change to one copy must be repeated in the others:

- **`TwitterMediaItem`, `RedditMediaItem` and `BlueskyMediaItem`** (`downloader/visual/`) are the same `{URL, Type}` struct under three names. `media.go` converts each to `urlMediaItem` and sends them all with `sendURLMediaPost`.
- **yt-dlp video downloads** in TikTok, Reddit, Instagram and YouTube Shorts (`downloader/visual/`) repeat the same steps: create a temp folder, run yt-dlp, find the `.mp4`, shrink it to fit Telegram's 50 MB limit.
- **Facebook link list**: the link shapes the bot treats as one Facebook post are listed in both `downloader/visual/facebook.go` (to pick links out of messages) and `scraper/src/extractors/facebook-parse.ts` (to refuse anything else before opening a page).
- **Track matching** (`downloader/audio/`): `FindBestMatchForSource` and `FindBestAppleMusicMatchForSource` differ only in the allowed duration difference (10 s and 15 s). The duration-difference calculation is written out five times across `matching.go` and `applemusic.go`.

### Only 3 messages are handled at a time

The bot handles at most 3 messages at the same time (`maxConcurrentJobs` in `main.go`), in private chats and groups alike. Each message can run yt-dlp and ffmpeg, so the limit keeps a burst of links from overloading the server. Further messages wait until a slot is free, so during a busy moment a reply can take longer than usual.

Because messages are handled in parallel, replies can arrive out of order: if someone sends two links quickly, the one that finishes first is answered first.

### Tuning

These limits are constants in the code. Change them and rebuild the image (`sudo docker compose up --build -d`) to apply:

| Constant | File | Default | What it limits |
|---|---|---|---|
| `maxConcurrentJobs` | `main.go` | 3 | Messages handled at the same time. Raise it if the server has CPU and memory to spare. |
| `HTTPTimeout` | `helpers/timeouts.go` | 30 seconds | One HTTP request, such as a Spotify or YouTube lookup or a sticker download. |
| `ToolTimeout` | `helpers/timeouts.go` | 5 minutes | One run of yt-dlp, gallery-dl, ffmpeg or ffprobe. A run still going after this is stopped and the user gets the error message. |

`ToolTimeout` applies to each run separately. A large video can be re-encoded up to 4 times to fit Telegram's 50 MB limit, so it can take up to four times as long in total.
