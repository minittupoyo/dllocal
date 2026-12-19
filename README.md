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
mise run check    # go vet + go test + lint + ビルド
```

バックエンドは単一のGoバイナリ(SQLiteは純Goの `modernc.org/sqlite`)で、Dockerイメージは `distroless/static` ベースです。コンテナはrootで起動して `data/` の所有者を直したあと、UID/GID 1000(`PUID`/`PGID`で変更可)に降格します。

フロントエンドはVite + React + TypeScript + Tailwind CSS v4 + shadcn/ui(Base UI)です。コンポーネントは `npx shadcn@latest add <name>` で追加できます。

## 認証

`.env` の `DLLOCAL_PASSWORD` でログインパスワードを設定します(`.env.example` 参照、未設定だと `docker compose` が起動しません)。ログインは30日有効なCookieで、5分間に5回失敗すると一時的にロックされます。パスワードを変えると既存のセッションは無効になります。HTTPSのリバースプロキシ経由なら `X-Forwarded-Proto` を渡すとCookieにSecureが付きます。ログイン制限のIP判定には `X-Forwarded-For` を使い、信頼するプロキシは `TRUSTED_PROXIES`(IP/CIDRのカンマ区切り、省略時はループバックとプライベート帯)で指定します。

## API(アプリ連携)

認証はCookieのほか `Authorization: Bearer <token>` に対応しています(`/library/` も同様)。`POST /api/login` に `{"password": "...", "issue_token": true}` を送るとレスポンスに `token` が含まれます。トークンは30日有効で、期限内に `POST /api/token/refresh` を呼ぶと新しいトークン(`token`、`expires_in`)を発行します。

| メソッド/パス | 内容 |
|---|---|
| `GET /api/version` | `version` `api_version`(互換性のない変更で上がる) `auth_required`。認証不要 |
| `GET /api/works` | `q` `sort`(`added` `title` `maker` `release` `rating` `played`) `maker` `genre` `creator` `work_type` `age` `status` `favorite=1` `collection` `limit`(最大500) `offset` `brief=1`(説明文を省略)。総件数は `X-Total-Count` ヘッダ |
| `PUT /api/works/{id}/state` | `{favorite?, rating?(0〜5), status?("" `listening` `finished` `on_hold`)}` |
| `GET /api/works/{id}/cover?w=` | 縮小カバー(幅160/320/640に丸める、`data/cache/thumbs` にキャッシュ) |
| `GET /api/facets` | サークル・ジャンル・作品形式・年齢区分・クリエイター(役割別)の件数 |
| `GET /api/works/{id}/tracks` | 音声ファイルを自然順で返す。`url` `mime` と、同名の `.lrc/.vtt/.srt/.txt` を `subtitle` に含む |
| `GET /api/works/{id}/progress` | 再生位置。`last`(最後に再生したトラック)と `tracks`(トラックごと) |
| `PUT /api/works/{id}/progress` | `{path, position, duration?, updated_at?}`。保存済みより古い `updated_at` は無視(オフライン同期用) |
| `DELETE /api/works/{id}/progress` | リセット(`?path=` でトラック単位) |
| `GET /api/progress?limit=` | 作品ごとの最新の再生位置(新しい順) |
| `GET/POST /api/collections` | コレクション一覧・作成(`{name}`) |
| `GET/PATCH/DELETE /api/collections/{id}` | 詳細(作品一覧付き)・改名・削除 |
| `PUT /api/collections/{id}/works` | `{work_ids}` で中身と並び順を置き換え |
| `POST /api/collections/{id}/works`、`DELETE /api/collections/{id}/works/{work_id}` | 作品の追加・削除 |
| `GET /api/sync?since=` | `since` 以降に変わった作品・再生位置・コレクションと、削除されたものを返す。次回は `server_time` を `since` に渡す。`since` なし、または90日より前なら全件(`full: true`) |

## ライセンス

[MIT](LICENSE)
