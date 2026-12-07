# Lilfella

A Telegram bot that matches tracks across Spotify, Deezer, YouTube Music, and Apple Music. It can also download media from supported X/Twitter, Instagram, Reddit, YouTube Shorts, and TikTok links, including photo posts and carousels (sent as albums of up to 10, in post order). The Docker image includes yt-dlp, gallery-dl and ffmpeg.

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

## Known issues

### YouTube matches can miss tracks

When the bot looks for a Spotify, Deezer or Apple Music track on YouTube, it skips any video whose length differs from the track by more than 10 seconds. Official music videos often run 20–60 seconds longer than the album version because of intros and outros, so they are skipped. The bot then uses the next search result that fits, usually the plain audio upload. If none of the 10 search results fits, the reply has no YouTube Music link and no audio file.

If this happens too often, raise the tolerance for YouTube only (`durationToleranceMs` in `downloader/audio/matching.go` is shared with the Spotify and Deezer matching). Do not remove the check: without it, the bot links to the wrong video whenever a title matches.

### Duplicated code

Several parts of the code are near-copies of each other. A change to one copy must be repeated in the others:

- **Twitter and Reddit posts with several items** (`handleTwitterMedia` and `handleRedditMedia` in `media.go`) each have their own copy of the code that sends photos as albums and videos one by one, in post order.
- **`TwitterMediaItem` and `RedditMediaItem`** (`downloader/visual/`) are the same `{URL, Type}` struct under two names.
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
