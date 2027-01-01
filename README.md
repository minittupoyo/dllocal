# DLlocal

DLsiteからダウンロードしたzip/rar/自己解凍exeを展開・管理するローカルライブラリ。

```
cp docker-compose.example.yml docker-compose.yml   # 初回のみ(docker-compose.yml はgit管理外)
cp .env.example .env                                # DLLOCAL_PASSWORD を設定
docker compose up -d --build
```

http://localhost:8000 を開き、アーカイブをドロップするとアップロード・展開され、ファイル名の作品ID(RJxxxxxx等)からDLsiteのメタデータとカバー画像を自動取得します。

- 大きなファイルは `data/inbox/` に置き「inbox取込」で取り込めます(成功したファイルは削除)
- データは `data/` に保存されます(`library/` 展開先、`library.db` メタデータ)
- WAVは取り込み後に裏でFLACへ変換し、デコード結果の一致を確認してから元のWAVを削除します。起動時には既存の作品も変換します。32bit(整数 / float)は24bitに変換します。64bit floatのWAV、フルスケール(±1.0)を超えるサンプルがある32bit floatのWAV、同名の `.flac` があるもの、ゲーム・ツール(作品形式で判定、または `.exe` を含む作品)は変換しません。環境変数 `WAV_TO_FLAC` で `all`(既定) / `int`(32bit floatは変換しない) / `off`(変換しない)を選べます
- ファイル名にIDがない場合は作品ID欄に入力して「DLsiteから再取得」
- 認証なし。LAN内・ローカル専用で使ってください

## 著作権に関する注意

- 正規に購入・ダウンロードした作品を、私的使用の範囲(個人または家庭内)で管理する目的でのみ使用してください
- 作品ファイルや展開したデータを第三者に配布・公開・共有することは、著作権法で禁じられています
- インターネットに公開したり、他人がアクセスできる環境で運用したりしないでください
- メタデータとカバー画像はDLsiteの公開ページから取得します。取得した情報の著作権は各権利者に帰属します
- 本ソフトウェアの利用によって生じた問題について、作者は責任を負いません

## 開発

[mise](https://mise.jdx.dev/)でGo 1.26とNode 22を用意します。

```
mise install
mise run server   # バックエンド(http://localhost:8000)
mise run web      # フロントエンド(http://localhost:5173、/api は8000へプロキシ)
mise run openapi  # API仕様(server/openapi.json)を再生成
mise run check    # API仕様の確認 + go vet + go test + lint + ビルド
```

バックエンドは単一のGoバイナリ(SQLiteは純Goの `modernc.org/sqlite`)で、Dockerイメージは `distroless/static` ベースに、WAV→FLAC変換用の最小構成の静的ffmpegを加えたものです。Dockerを使わずに動かす場合は、`PATH` に `ffmpeg` があるときだけ変換します(ないと変換のテストもスキップされます)。コンテナはrootで起動して `data/` の所有者を直したあと、UID/GID 1000(`PUID`/`PGID`で変更可)に降格します。

フロントエンドはVite + React + TypeScript + Tailwind CSS v4 + shadcn/ui(Base UI)です。コンポーネントは `npx shadcn@latest add <name>` で追加できます。

## 認証

`.env` の `DLLOCAL_PASSWORD` でログインパスワードを設定します(`.env.example` 参照、未設定だと `docker compose` が起動しません)。ログインは30日有効なCookieで、5分間に5回失敗すると一時的にロックされます。パスワードを変えると既存のセッションは無効になります。HTTPSのリバースプロキシ経由なら `X-Forwarded-Proto` を渡すとCookieにSecureが付きます。ログイン制限のIP判定には `X-Forwarded-For` を使い、信頼するプロキシは `TRUSTED_PROXIES`(IP/CIDRのカンマ区切り、省略時はループバックとプライベート帯)で指定します。

## API

APIドキュメントはWeb版の設定メニュー「APIドキュメント」(`/docs`)で見られます。仕様はOpenAPI 3.1で `server/openapi.json` にあり、`/api/openapi.json` から取得してクライアントコードの生成にも使えます。

仕様は `scripts/gen-openapi.py`(Python 3、標準ライブラリのみ)から生成します。APIを追加・変更したらこのスクリプトを編集して `mise run openapi` を実行してください。`mise run check` は、JSONの再生成漏れと、登録されているルートと仕様の食い違いを検出します。

## ライセンス

[MIT](LICENSE)
