<!-- SPDX-License-Identifier: AGPL-3.0-or-later -->

# dfmpd-source-ytdlp

DFMPDの明示URL向けSource/Metadataコネクタ。yt-dlpは独立した子プロセスとして
使い、短命の配信URLとHTTP headersはprivate Descriptorだけで渡す。
Sourceインスタンスごとにcookieファイルを分け、アカウントを独立させられる。

必要: Linux、Go（go.mod参照）、yt-dlp。対象サイトが要求するJS runtime等は
yt-dlp側の導入要件を満たすこと。TLS検証を無効化する引数は渡さない。

```sh
GOWORK=off go build -o dfmpd-source-ytdlp ./cmd/dfmpd-source-ytdlp
GOWORK=off go test ./...
```

公開SDK `v0.0.0-20261230133754-df96cfdf902a` を使い、兄弟SDKへのreplaceは不要。公開リポジトリ: https://github.com/dfmpd/dfmpd-source-ytdlp 。
stdioはconnector v2。Sourceはsearch/browse（単一URL）/import/resolve、Metadataはget。
通常検索・関連動画・リモートPlaylist展開・ダウンロード保存は初版の対象外。
Queueはcanonical public webpage URLをSource内の項目IDとして保持し、配信URLを保存しない。
再生直前に再抽出する。変更操作や抽出の自動再送は行わない。

```toml
# plugins.toml
[implementations.video]
kind = "connector"
executable = "/absolute/bin/dfmpd-source-ytdlp"
expected_name = "dfmpd-source-ytdlp"
[implementations.video.categories]
source = 1
metadata = 1
[instances.videos]
implementation = "video"
config = "videos.toml"
```

```toml
# videos.toml (0600)
executable = "yt-dlp"
# 省略時はyoutube.com/www.youtube.com/m.youtube.com/youtu.be
allowed_hosts = ["youtube.com", "www.youtube.com", "m.youtube.com", "youtu.be"]
# 必要な場合だけ明示指定。browser cookieを自動取得しない。
# cookie_file = "/absolute/private/account.cookies.txt"
```

daemon設定のconnectorsにvideosを追加する。cookieファイルは通常ファイル0600。
パスだけを設定し、cookie本文やログイン情報をargv・public IPC・ログへ渡さない。
秘密付きURLをIdentityに登録しない。URLのuserinfoや明らかな認証クエリは拒否する。
allowed_hostsは明示的な閲覧元の制限であり、yt-dlpや対象サイトをsandbox化するものではない。

```sh
dfmpc play-url videos 'https://www.youtube.com/watch?v=VIDEO_ID'
```

単一の音声/映像ストリームを優先する。最高画質の分離DASH/複数入力は未対応で、
取得できない場合はエラー。抽出は8秒・stdout 4 MiB・同時2件の上限。
ネットワークやサイトのchallengeで期限を超える場合がある。ブラウザー認証の更新は明示操作。
子プロセスgroupを回収し、遅延応答を再利用しない。SIGKILLされたコネクタや
groupから離脱した子/停止しないカーネル処理の保証限界はDaemonと同じ。

テストでは提供された/利用許可のある素材または生成した映像を使う。
通常テストは実サイトへアクセスしない。

Public metadata is cached separately for five minutes / at most 64 references;
stream URLs and auth headers are never retained in that metadata cache. Resolve
always performs fresh extraction. Actual YouTube extraction and Core -> mpv null
video decoding/controls/Queue/cleanup passed using a music-free public test video.
Ordinary tests stay offline; opt in with DFMPD_YTDLP_TEST_URL for extraction-only
or Core/contrib/development/youtube-e2e.py --url for full decoding. No account cookies
were imported automatically, and private diagnostics stay suppressed.

## License

DFMPD-authored software in this repository is licensed under the
GNU Affero General Public License, version 3 or (at your option) any later
version (`AGPL-3.0-or-later`). See [LICENSE](LICENSE) for the version 3 text.

Third-party software and materials retain their own licenses. Running an
external program does not relicense it under this repository's license.

New standalone documentation is intended to use
[CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/) and must carry
an explicit license notice. This policy does not retroactively relicense
existing documentation; files without a separate notice retain this
repository's existing license. Source code and code examples remain under
`AGPL-3.0-or-later` unless explicitly stated otherwise.
