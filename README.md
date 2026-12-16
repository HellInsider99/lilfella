# Lilfella

A Telegram bot that matches tracks across Spotify, Deezer, YouTube Music, and Apple Music. It can also download media from supported X/Twitter, Bluesky, Instagram, Threads, Reddit, YouTube Shorts, and TikTok links, including photo posts and carousels (sent as albums of up to 10, in post order). The Docker image includes yt-dlp, gallery-dl and ffmpeg. Threads posts are read by a second service, `scraper` (see [Threads scraper](#threads-scraper)).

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

## Threads scraper

yt-dlp and gallery-dl can't read Threads, and Meta's API doesn't serve other people's posts. So the `scraper/` folder holds a small TypeScript service that reads public Threads posts in headless Chromium (Playwright), logged out. It needs no account. Docker Compose builds and starts it next to the bot, with no published port: only the bot can reach it.

### How it works

1. The bot sends the post link to the scraper: `GET http://scraper:3000/threads?url=<post link>`.
2. The scraper checks the link and rebuilds it as `https://www.threads.com/@user/post/CODE`, so the browser never opens anything other than a Threads post.
3. It opens that page in a new, logged-out browser tab. Images, video, fonts and CSS are blocked: nothing needs to appear on screen, and the page loads faster without them.
4. It reads the post from the data the page loads for itself, not from what the page shows:
   - first from the JSON that Threads embeds in the HTML, in `<script type="application/json">` tags, for its own app to draw the page;
   - if the post isn't there, from the page's own GraphQL responses for up to 6 seconds.

   That data holds many posts (replies, suggestions), so the scraper picks the one whose `code` matches the link.
5. From that post it takes the author, the text and the media in post order. For a video it takes the video file. For a photo it takes the largest original image. For a carousel it does the same for each item.
6. It answers with JSON such as `{"author": "...", "text": "...", "items": [{"type": "photo", "url": "..."}]}`, or with an error code: `bad_url`, `not_found`, `restricted`, `timeout` or `internal`.
7. The bot downloads each file itself, but only from Meta's CDNs (`*.cdninstagram.com`, `*.fbcdn.net`). It converts WebP photos to JPEG, shrinks large videos to Telegram's limit and sends them with the text above.

Why it reads the data and not the page:

- **Stable:** Threads' CSS class names are generated and change often. The data field names (`caption`, `carousel_media`, `video_versions`) change much less.
- **Better media:** the data lists every size of every image, and direct video files. The visible page shows sized-down previews, and its videos often play from `blob:` links that can't be downloaded.
- **Fast and testable:** nothing has to render. The parsing is plain functions over JSON, tested against saved posts without a browser.

### Running it

- It keeps one browser running, opens at most 2 posts at a time and remembers each post for 10 minutes. A post takes about 1.5–3 s; the same post again is instant.
- Share links (`threads.com/share/…`) are redirects to a post. The bot follows them itself, accepting only Threads post or share links on the way, then reads the post as usual.
- Private posts, and posts Threads hides from logged-out visitors, fail with the usual error message. The second kind is age-restricted or sensitive posts, where Threads shows "This content isn't available to everyone"; the scraper log then says `restricted`. Reading those would need a logged-in session.
- View its log with `sudo docker compose logs -f scraper`. Each request is one line with the result and time.
- When Threads changes its page data, the bot answers every Threads link with the error message, and the scraper log says `not_found`. The parser is `scraper/src/extractors/threads-parse.ts`. The page-loading part is `scraper/src/extractors/threads.ts`.
- The scraper image is based on Microsoft's Playwright image, which already holds Node.js and the browsers. The server needs nothing besides Docker. The first build downloads about 2 GB, and the running browser uses a few hundred MB of memory.
- The image tag in `scraper/Dockerfile` must match the `playwright` version in `scraper/package.json`. Upgrade both together.
- To work on it locally: `cd scraper && npm install && npm test`. To run it outside Docker, also run `npx playwright install chromium` and `npm start`, and point the bot at it with `SCRAPER_URL` (default `http://localhost:3000`).

## Known issues

### YouTube matches can miss tracks

When the bot looks for a Spotify, Deezer or Apple Music track on YouTube, it skips any video whose length differs from the track by more than 10 seconds. Official music videos often run 20–60 seconds longer than the album version because of intros and outros, so they are skipped. The bot then uses the next search result that fits, usually the plain audio upload. If none of the 10 search results fits, the reply has no YouTube Music link and no audio file.

If this happens too often, raise the tolerance for YouTube only (`durationToleranceMs` in `downloader/audio/matching.go` is shared with the Spotify and Deezer matching). Do not remove the check: without it, the bot links to the wrong video whenever a title matches.

### Duplicated code

Several parts of the code are near-copies of each other. A change to one copy must be repeated in the others:

- **`TwitterMediaItem`, `RedditMediaItem` and `BlueskyMediaItem`** (`downloader/visual/`) are the same `{URL, Type}` struct under three names. `media.go` converts each to `urlMediaItem` and sends them all with `sendURLMediaPost`.
- **yt-dlp video downloads** in TikTok, Reddit, Instagram and YouTube Shorts (`downloader/visual/`) repeat the same steps: create a temp folder, run yt-dlp, find the `.mp4`, shrink it to fit Telegram's 50 MB limit.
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
