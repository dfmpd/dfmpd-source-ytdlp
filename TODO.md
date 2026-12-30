# Progress

- [x] Explicit public URL import, late resolution and private HTTP descriptors.
- [x] Separate cookie file and bounded child ownership per configured instance.
- [x] Fixture/race, real installed extractor on an own localhost video, Core/Playback/mpvpaper and systemd persistence/stress E2E.
- [x] Real public YouTube extraction and decoded mpv video/Queue/controls (music-free test video, null output).
- [x] Public-only metadata cache; Resolve remains fresh.
- [ ] Distinct real account cookie acceptance (no cookies imported automatically).
- [x] Publish SDK and remove development replace only when authorized. (SDK公開済み。利用側の依存固定・独立検証も完了。)
- [ ] Multiple DASH inputs, text search and remote Playlist support remain future work.

## 公開SDK依存と文書再編（2026-12-30）

- [x] SDK `v0.0.0-20261230133754-df96cfdf902a` の公開を確認。利用側6モジュールからローカルreplaceを除去。
- [x] 隣接SDKなしの各利用側一時コピーでtest・race・vet・buildを確認。
- [x] 利用側の依存固定と人向け文書の再編を完了。
- 人向け文書はWebsiteで目的別に再編。厳密な型・通信契約と過去の検証記録は各リポジトリへ残す。
