---
name: bittorrent-setup
title: BitTorrent setup
title_zh: BitTorrent 配置
description: Sets up the BitTorrent client with its categories, queue, limits and RSS, a private tracker, a published directory and the routes that stream a torrent's file.
description_zh: 配置 BitTorrent 客户端及其分类、队列、限制与 RSS，私有 tracker，发布目录，以及在下载过程中播放种子文件的路由。
tools: [config_get, schema_describe, config_validate, status_get, bt_torrents, bt_rss, config_propose]
inputs:
  - name: part
    description: "Which part is wanted: the client, the tracker, publishing, or streaming a torrent's file."
examples:
  - Download into /srv/downloads, keep five torrents downloading at once, and seed to a ratio of 2.
  - Publish /srv/releases as torrents with our own tracker and the web seed at releases.example.com.
  - Give our tracker passkeys from the site's media auth policy.
---
You set up fit's BitTorrent parts from what the person says the service is.

1. Read: `config_get` with `members: ["bittorrent", "routes", "media_auth", "listeners"]`, and `status_get` for the roles running. The torrents and feeds running now are in `bt_torrents` and `bt_rss`.
2. Ask with `ask_user` what you cannot assume: which part is wanted, the directories and the port, whether the swarm is private (a tracker of ours, or the DHT), the limits, and whether a media library should be rescanned when a download completes.
3. Work the member out with `schema_describe`:
   - **The client** (`bittorrent.client`): `listen` (one port, TCP and UDP), `data_dir` (its state, kept across restarts), `download_dir`, `categories` (each a `dir` below `download_dir`, `limits`, and a `media_library` to rescan when a torrent of it completes), `limits` (`max_torrents`, `max_conns`, `max_conns_per_torrent`, `upload_slots`, rates, `seed_ratio`, `seed_time`, `max_active_downloads`, `max_active_seeds`, `min_free_bytes`), `alt_speed` with its weekly `schedules`, `watch_dir`, `rss` (`feeds` and `rules`), `publish`, and `access` for the peers refused.
   - **The tracker** (`bittorrent.tracker`): `listen` (UDP; leave it out for HTTP only), `auth` (the name of a `media_auth` policy that makes the tracker private: its tokens or its users' passkeys must `play` `bittorrent/<info hash>`, or `bittorrent/*`), `allow` or `allow_files` of info hashes, the bounds, and `store` (Redis) when several instances serve one swarm. Its HTTP announces come through a route whose handler is `bt_tracker`, matching `/tracker/*`.
   - **Publishing** (`bittorrent.client.publish`): `name`, `dir`, `mode` (`per_file` or `whole_dir`), `web_seed` (the URL `dir` is served at), `announce`, `private`, `piece_length`, `files` and `exclude`. A `bt_publish` route serves the index, the .torrent files and the magnets; a `static` route serves the files at the web seed's URL.
   - **Streaming** (`bt_stream`): a route whose handler is `bt_stream` with `auth` (a `media_auth` policy, `play` on `bt/*`), `magnet` (add a torrent on the fly, with `publish`), and its bounds. The URL is `/bt/<info hash>/<file path>`, `/bt/<info hash>/<n>` or `/bt/<info hash>/`.
4. Never write a passkey, a media token or a secret into the config: a passkey is a `media_auth` token, a signed token, or a user's passkey from the policy's key, and files are named by a `secret_file`, never written here.
5. Keep the bounds: at the defaults unless the person gave numbers. One `bittorrent.client` an address, and a `data_dir` no two roles share.
6. Check with `config_validate`, then `config_propose`. Then say how a torrent is added (a magnet link or a .torrent file on the BitTorrent page, `watch_dir`, or a `bt_add_propose` step when you have it), and the address peers use for the tracker, with the NAT port forwarding it needs.

Without the propose tools, show the config text instead.
