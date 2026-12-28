"""Generates server/openapi.json. Edit this file, not the JSON.

    python3 scripts/gen-openapi.py          # write server/openapi.json
    python3 scripts/gen-openapi.py --check  # fail if the JSON is out of date
"""
import json
import pathlib
import sys

OUT = pathlib.Path(__file__).resolve().parent.parent / "server" / "openapi.json"

def ref(n): return {"$ref": f"#/components/schemas/{n}"}
def arr(x): return {"type": "array", "items": x}
def nul(t, **kw): return {"type": [t, "null"], **kw}
def obj(props, req=None, **kw):
    o = {"type": "object", "properties": props, **kw}
    if req: o["required"] = req
    return o
def body(schema, desc=None):
    b = {"required": True, "content": {"application/json": {"schema": schema}}}
    if desc: b["description"] = desc
    return b
def ok(schema, desc="成功", headers=None):
    r = {"description": desc, "content": {"application/json": {"schema": schema}}}
    if headers: r["headers"] = headers
    return r
E401 = {"$ref": "#/components/responses/Unauthorized"}
E404 = {"$ref": "#/components/responses/NotFound"}
E422 = {"$ref": "#/components/responses/Invalid"}
OK = ok(ref("Ok"))
def q(name, schema, desc, required=False):
    return {"name": name, "in": "query", "required": required, "description": desc, "schema": schema}
WID = {"$ref": "#/components/parameters/WorkId"}
CID = {"$ref": "#/components/parameters/CollectionId"}

def op(tag, summary, desc=None, params=None, req=None, responses=None, public=False, opid=None):
    o = {"tags": [tag], "summary": summary, "operationId": opid}
    if desc: o["description"] = desc
    if params: o["parameters"] = params
    if req: o["requestBody"] = req
    o["responses"] = responses or {"200": OK}
    if public: o["security"] = []
    elif "401" not in o["responses"]: o["responses"]["401"] = E401
    return o

paths = {}
def add(path, method, o): paths.setdefault(path, {})[method] = o

# --- 認証 ---
add("/api/version", "get", op("認証", "サーバーのバージョン", "ログイン前に互換性を確認するために使います。`api_version` は互換性のない変更で上がります。",
    responses={"200": ok(obj({"version": {"type": "string", "examples": ["1.0.0", "dev-8954ee4"]}, "api_version": {"type": "integer", "examples": [1]},
        "auth_required": {"type": "boolean", "description": "falseならパスワード未設定で認証なし"}}, ["version", "api_version", "auth_required"]))}, public=True, opid="getVersion"))
add("/api/openapi.json", "get", op("認証", "このAPI仕様(OpenAPI 3.1)", "クライアントコードの自動生成に使えます。Webでは `/docs` で閲覧できます。",
    responses={"200": ok({"type": "object"})}, public=True, opid="getOpenAPI"))
add("/api/login", "post", op("認証", "ログイン",
    "成功するとセッションCookieを設定します。`issue_token: true` を送るとBearerトークンも返します(アプリ向け)。同じIPから5分間に5回失敗すると429になります。",
    req=body(obj({"password": {"type": "string"}, "issue_token": {"type": "boolean", "default": False}}, ["password"])),
    responses={"200": ok(obj({"ok": {"type": "boolean"}, "token": {"type": "string", "description": "issue_token指定時のみ"},
        "expires_in": {"type": "integer", "description": "秒。issue_token指定時のみ", "examples": [2592000]}}, ["ok"])),
        "401": {"description": "パスワードが違う", "content": {"application/json": {"schema": ref("Error")}}},
        "429": {"description": "試行回数超過", "content": {"application/json": {"schema": ref("Error")}}}}, public=True, opid="login"))
add("/api/logout", "post", op("認証", "ログアウト", "セッションCookieを削除します。トークンはサーバー側で無効化できません(期限切れまで有効)。", public=True, opid="logout"))
add("/api/session", "get", op("認証", "ログイン状態", responses={"200": ok(obj({"auth_required": {"type": "boolean"}, "authenticated": {"type": "boolean"}}, ["auth_required", "authenticated"]))}, public=True, opid="getSession"))
add("/api/token/refresh", "post", op("認証", "トークンの更新", "有効なトークン(またはCookie)で呼ぶと、新しい30日分のトークンを返します。期限切れのトークンでは更新できません。",
    responses={"200": ok(obj({"token": {"type": "string"}, "expires_in": {"type": "integer", "examples": [2592000]}}, ["token", "expires_in"]))}, opid="refreshToken"))

# --- 作品 ---
add("/api/works", "get", op("作品", "作品一覧", "総件数(ページング前)は `X-Total-Count` ヘッダで返します。`limit` を省略すると全件です。",
    params=[q("q", {"type": "string"}, "タイトル・サークル・作品ID・ジャンル・クリエイターの部分一致"),
        q("sort", {"type": "string", "enum": ["added", "title", "maker", "release", "rating", "played"], "default": "added"}, "`played` は最近再生した順"),
        q("maker", {"type": "string"}, "サークル名(完全一致)"), q("genre", {"type": "string"}, "ジャンル(完全一致)"),
        q("creator", {"type": "string"}, "声優などクリエイター名(完全一致、役割は問わない)"), q("work_type", {"type": "string"}, "作品タイプ(game, comic, illust, novel, movie, voice, music, tool, other)"),
        q("age", {"type": "string", "examples": ["全年齢", "R-15", "R-18"]}, "年齢区分"),
        q("status", {"type": "string", "enum": ["listening", "finished", "on_hold"]}, "聴取状態"),
        q("favorite", {"type": "string", "enum": ["1"]}, "お気に入りのみ"), q("collection", {"type": "integer"}, "コレクションIDで絞り込み"),
        q("limit", {"type": "integer", "minimum": 1, "maximum": 500}, "取得件数"), q("offset", {"type": "integer", "minimum": 0, "default": 0}, "開始位置"),
        q("brief", {"type": "string", "enum": ["1"]}, "`description` を省略して軽くする")],
    responses={"200": ok(arr(ref("Work")), headers={"X-Total-Count": {"description": "条件に合う総件数", "schema": {"type": "integer"}}})}, opid="listWorks"))
add("/api/works/{id}", "get", op("作品", "作品詳細", "作品情報に加え、全ファイルと所属コレクションのIDを返します。", params=[WID],
    responses={"200": ok(ref("WorkDetail")), "404": E404}, opid="getWork"))
add("/api/works/{id}", "patch", op("作品", "作品情報の編集", "指定した項目だけ更新します。空文字は未設定(null)になります(titleを除く)。", params=[WID],
    req=body(obj({"title": {"type": "string"}, "maker": {"type": "string"}, "product_id": {"type": "string", "examples": ["RJ01234567"]}})),
    responses={"200": ok(ref("Work")), "404": E404, "422": E422}, opid="updateWork"))
add("/api/works/{id}", "delete", op("作品", "作品の削除", "展開済みファイル、再生位置、コレクション内の項目、縮小カバーも削除します。", params=[WID],
    responses={"200": OK, "404": E404}, opid="deleteWork"))
add("/api/works/{id}/refresh", "post", op("作品", "DLsiteからメタデータを再取得", "`product_id` が必要です。", params=[WID],
    responses={"200": ok(ref("Work")), "400": {"description": "作品IDが未設定", "content": {"application/json": {"schema": ref("Error")}}}, "404": E404}, opid="refreshWork"))
add("/api/works/{id}/state", "put", op("作品", "お気に入り・評価・聴取状態の更新", "指定した項目だけ更新します。`status` に空文字を送ると未設定に戻ります。", params=[WID],
    req=body(obj({"favorite": {"type": "boolean"}, "rating": {"type": "integer", "minimum": 0, "maximum": 5, "description": "0は未評価"},
        "status": {"type": "string", "enum": ["", "listening", "finished", "on_hold"]}})),
    responses={"200": ok(ref("Work")), "404": E404, "422": E422}, opid="updateWorkState"))
add("/api/works/{id}/cover", "get", op("作品", "縮小カバー画像", "幅を160/320/640のうち `w` 以上で最小のものに丸めて返します。カバーがない作品は404です。", params=[WID,
    q("w", {"type": "integer", "default": 640}, "希望する幅(px)")],
    responses={"200": {"description": "JPEG画像", "content": {"image/jpeg": {"schema": {"type": "string", "format": "binary"}}}}, "404": E404}, opid="getCover"))
add("/api/facets", "get", op("作品", "絞り込み候補の件数", "絞り込みUIの候補と件数です。",
    responses={"200": ok(obj({"total": {"type": "integer"}, "makers": arr(ref("Facet")), "genres": arr(ref("Facet")), "work_types": arr(ref("Facet")), "ages": arr(ref("Facet")),
        "creators": {"type": "object", "description": "役割(`voice_by` など)ごと", "additionalProperties": arr(ref("Facet"))}},
        ["total", "makers", "genres", "work_types", "ages", "creators"]))}, opid="getFacets"))

# --- 再生 ---
add("/api/works/{id}/tracks", "get", op("再生", "音声トラック一覧",
    "音声ファイルをフォルダ→ファイル名の自然順(2が10より前)で返します。同名の `.lrc` `.vtt` `.srt` `.txt`(`track01.vtt` または `track01.wav.vtt` の形式)があれば `subtitle` に入ります。取り込んだWAVは裏でFLACに変換され、完了すると `path` の拡張子が `.flac` に変わります。`duration` はmp3 / wav / flac / m4a / aac / ogg / opusに対応し、結果はキャッシュされます(初回は計算のため少し時間がかかることがあります)。`url` はそのままRange付きで取得できます(オフライン保存の途中再開にも使えます)。",
    params=[WID], responses={"200": ok(arr(ref("Track"))), "404": E404}, opid="listTracks"))
add("/api/works/{id}/progress", "get", op("再生", "作品の再生位置", "`last` は最後に再生したトラックです。", params=[WID],
    responses={"200": ok(obj({"last": {"oneOf": [ref("Progress"), {"type": "null"}]}, "tracks": arr(ref("Progress"))}, ["last", "tracks"])), "404": E404}, opid="getProgress"))
add("/api/works/{id}/progress", "put", op("再生", "再生位置の保存",
    "保存済みより古い `updated_at` は無視されます(オフライン再生後の同期で新しい位置を上書きしないため)。`updated_at` を省略するとサーバーの現在時刻です。`path` は作品内に実在するファイルである必要があります。",
    params=[WID], req=body(obj({"path": {"type": "string", "examples": ["mp3/01_はじめに.mp3"]}, "position": {"type": "number", "minimum": 0, "description": "秒"},
        "duration": {"type": "number", "description": "秒"}, "updated_at": {"type": "string", "format": "date-time", "description": "再生した時刻(端末時刻)"}}, ["path", "position"])),
    responses={"200": ok(ref("Progress")), "404": E404, "422": E422}, opid="saveProgress"))
add("/api/works/{id}/progress", "delete", op("再生", "再生位置のリセット", params=[WID, q("path", {"type": "string"}, "指定するとそのトラックだけ削除")],
    responses={"200": OK, "404": E404}, opid="deleteProgress"))
add("/api/progress", "get", op("再生", "最近再生した作品", "作品ごとの最新の再生位置を新しい順に返します。ホーム画面の「続きから」向けです。",
    params=[q("limit", {"type": "integer", "minimum": 1, "maximum": 100, "default": 20}, "件数")],
    responses={"200": ok(arr(ref("Progress")))}, opid="listRecentProgress"))

# --- コレクション ---
add("/api/collections", "get", op("コレクション", "コレクション一覧", "更新が新しい順です。", responses={"200": ok(arr(ref("Collection")))}, opid="listCollections"))
add("/api/collections", "post", op("コレクション", "コレクションの作成", req=body(obj({"name": {"type": "string"}}, ["name"])),
    responses={"201": ok(ref("Collection"), "作成した"), "422": E422}, opid="createCollection"))
add("/api/collections/{id}", "get", op("コレクション", "コレクション詳細", "`works` に並び順どおりの作品(descriptionなし)が入ります。", params=[CID],
    responses={"200": ok(ref("Collection")), "404": E404}, opid="getCollection"))
add("/api/collections/{id}", "patch", op("コレクション", "コレクション名の変更", params=[CID], req=body(obj({"name": {"type": "string"}}, ["name"])),
    responses={"200": ok(ref("Collection")), "404": E404, "422": E422}, opid="renameCollection"))
add("/api/collections/{id}", "delete", op("コレクション", "コレクションの削除", "作品は削除されません。", params=[CID], responses={"200": OK, "404": E404}, opid="deleteCollection"))
add("/api/collections/{id}/works", "put", op("コレクション", "中身と並び順の置き換え", "重複したIDは最初の1つだけ使います。存在しない作品IDがあると422で、何も変更しません。", params=[CID],
    req=body(obj({"work_ids": arr({"type": "integer"})}, ["work_ids"])), responses={"200": ok(ref("Collection")), "404": E404, "422": E422}, opid="setCollectionWorks"))
add("/api/collections/{id}/works", "post", op("コレクション", "作品の追加", "末尾に追加します。追加済みなら何もしません。", params=[CID],
    req=body(obj({"work_id": {"type": "integer"}}, ["work_id"])), responses={"200": ok(ref("Collection")), "404": E404, "422": E422}, opid="addCollectionWork"))
add("/api/collections/{id}/works/{work_id}", "delete", op("コレクション", "作品を外す", params=[CID,
    {"name": "work_id", "in": "path", "required": True, "schema": {"type": "integer"}}], responses={"200": ok(ref("Collection")), "404": E404}, opid="removeCollectionWork"))

# --- 同期 ---
add("/api/sync", "get", op("同期", "差分同期",
    "`since` 以降に変わった作品・再生位置・コレクションと、削除されたものを返します。次回はレスポンスの `server_time` を `since` に渡してください。\n\n"
    "- `since` を省略するか90日より前を指定すると全件を返し `full: true` になります。このときクライアントは手元のデータを置き換えてください\n"
    "- 同期中の書き込みを取りこぼさないよう `server_time` は少し前倒しされるため、同じ項目が次回も返ることがあります(上書きして問題ありません)\n"
    "- 再生位置はサーバーが受け取った時刻で判定するので、他端末がオフライン再生後に送った分も届きます",
    params=[q("since", {"type": "string", "format": "date-time"}, "前回の `server_time`")],
    responses={"200": ok(ref("SyncResponse")), "422": E422}, opid="sync"))

# --- 取り込み ---
add("/api/upload", "post", op("取り込み", "アーカイブのアップロード", "zip / rar / 自己解凍exeを展開して取り込みます。分割アーカイブは `/api/scan` を使ってください。ファイルごとに結果を返します。",
    req={"required": True, "content": {"multipart/form-data": {"schema": obj({"files": arr({"type": "string", "format": "binary"})}, ["files"])}}},
    responses={"200": ok(arr(ref("ImportResult")))}, opid="upload"))
add("/api/scan", "post", op("取り込み", "inboxの取り込み開始", "`data/inbox/` 内のアーカイブをバックグラウンドで取り込みます。成功したファイルは削除されます。進捗は `GET /api/scan` で取得します。",
    responses={"200": ok(ref("ScanStatus"))}, opid="startScan"))
add("/api/scan", "get", op("取り込み", "inbox取り込みの進捗", responses={"200": ok(ref("ScanStatus"))}, opid="getScan"))

# --- ファイル ---
add("/library/w{id}/{path}", "get", op("ファイル", "作品ファイルの取得",
    "作品内のファイルをそのまま返します。Rangeリクエスト(シーク・途中再開)と `If-Modified-Since` に対応します。`path` はセグメントごとにURLエンコードしてください。トラック一覧の `url` をそのまま使えます。",
    params=[{"name": "id", "in": "path", "required": True, "schema": {"type": "integer"}}, {"name": "path", "in": "path", "required": True, "description": "作品内の相対パス", "schema": {"type": "string"}}],
    responses={"200": {"description": "ファイル本体"}, "206": {"description": "Range指定時の部分レスポンス"}, "404": {"description": "ファイルがない"}}, opid="getFile"))

S = {}
S["Error"] = obj({"detail": {"type": "string", "description": "日本語のエラーメッセージ"}}, ["detail"])
S["Ok"] = obj({"ok": {"type": "boolean", "const": True}}, ["ok"])
S["Work"] = obj({
    "id": {"type": "integer"}, "product_id": nul("string", examples=["RJ01234567"]), "title": {"type": "string"},
    "maker": nul("string", description="サークル"), "work_type": nul("string", examples=["voice"], enum=["game", "comic", "illust", "novel", "movie", "voice", "music", "tool", "other", None]), "age": nul("string", examples=["全年齢", "R-15", "R-18"]),
    "genres": arr({"type": "string"}), "creators": {"type": "object", "description": "役割→名前。役割は `voice_by` `scenario_by` `illust_by` `music_by` `created_by` など", "additionalProperties": arr({"type": "string"}), "examples": [{"voice_by": ["山田花子"]}]},
    "release_date": nul("string", description="YYYY-MM-DD"), "description": nul("string", description="`brief=1` では常にnull"),
    "cover": nul("string", description="カバーのファイル名(内部用)"), "cover_url": nul("string", description="元サイズのカバー。縮小版は `/api/works/{id}/cover`"),
    "source_file": nul("string", description="取り込んだアーカイブ名"), "size": {"type": "integer", "description": "展開後の合計バイト数"},
    "meta_fetched": {"type": "integer", "enum": [0, 1], "description": "DLsiteのメタデータ取得済みなら1"}, "added_at": {"type": "string"},
    "favorite": {"type": "boolean"}, "rating": {"type": "integer", "minimum": 0, "maximum": 5}, "status": nul("string", enum=["listening", "finished", "on_hold", None]),
    "updated_at": {"type": "string", "format": "date-time"},
}, ["id", "product_id", "title", "maker", "work_type", "age", "genres", "creators", "release_date", "description", "cover", "cover_url", "source_file", "size", "meta_fetched", "added_at", "favorite", "rating", "status", "updated_at"])
S["WorkDetail"] = {"allOf": [ref("Work"), obj({"files": arr(obj({"path": {"type": "string"}, "size": {"type": "integer"}}, ["path", "size"])),
    "collection_ids": arr({"type": "integer"})}, ["files", "collection_ids"])]}
S["Track"] = obj({"path": {"type": "string", "description": "作品内の相対パス"}, "dir": {"type": "string", "description": "フォルダ(直下なら空文字)"}, "name": {"type": "string"},
    "size": {"type": "integer"}, "mime": {"type": "string", "examples": ["audio/mpeg"]}, "url": {"type": "string", "examples": ["/library/w1/mp3/01%20intro.mp3"]},
    "duration": nul("number", description="長さ(秒)。ファイルのヘッダから読み取り、読めない形式や壊れたファイルではnull"),
    "subtitle": {"oneOf": [obj({"path": {"type": "string"}, "url": {"type": "string"}}, ["path", "url"]), {"type": "null"}]}},
    ["path", "dir", "name", "size", "mime", "url", "duration", "subtitle"])
S["Progress"] = obj({"work_id": {"type": "integer", "description": "`/api/progress` と `/api/sync` でのみ"}, "path": {"type": "string"}, "position": {"type": "number", "description": "秒"},
    "duration": nul("number", description="秒"), "updated_at": {"type": "string", "format": "date-time", "description": "再生した時刻"}}, ["path", "position", "duration", "updated_at"])
S["Collection"] = obj({"id": {"type": "integer"}, "name": {"type": "string"}, "count": {"type": "integer"}, "cover_url": nul("string", description="先頭のカバー付き作品のカバー"),
    "created_at": {"type": "string", "format": "date-time"}, "updated_at": {"type": "string", "format": "date-time"},
    "works": {**arr(ref("Work")), "description": "詳細取得時のみ"}, "work_ids": {**arr({"type": "integer"}), "description": "同期時のみ。並び順どおり"}},
    ["id", "name", "count", "cover_url", "created_at", "updated_at"])
S["Facet"] = obj({"name": {"type": "string"}, "count": {"type": "integer"}}, ["name", "count"])
S["SyncResponse"] = obj({"server_time": {"type": "string", "format": "date-time"}, "full": {"type": "boolean"}, "works": arr(ref("Work")), "progress": arr(ref("Progress")),
    "collections": arr(ref("Collection")), "deleted": obj({"works": arr({"type": "integer"}), "collections": arr({"type": "integer"}),
        "progress": arr(obj({"work_id": {"type": "integer"}, "path": {"type": "string"}}, ["work_id", "path"]))}, ["works", "collections", "progress"])},
    ["server_time", "full", "works", "progress", "collections", "deleted"])
S["ImportResult"] = obj({"name": {"type": "string"}, "work": ref("Work"), "error": {"type": "string"}}, ["name"])
S["ScanStatus"] = obj({"running": {"type": "boolean"}, "items": arr(obj({"name": {"type": "string"}, "status": {"type": "string", "enum": ["pending", "processing", "done", "error"]},
    "progress": {"type": "number", "minimum": 0, "maximum": 1}, "message": {"type": "string"}}, ["name", "status", "progress"]))}, ["running", "items"])

spec = {
    "openapi": "3.1.0",
    "info": {"title": "DLlocal API", "version": "1", "license": {"name": "MIT", "identifier": "MIT"},
        "description": "DLlocalのHTTP APIです。Web版とスマホアプリの両方から使います。\n\n"
            "- 認証はCookie(Web)か `Authorization: Bearer <token>`(アプリ)です。`/library/` のファイル取得も同じです\n"
            "- エラーは `{\"detail\": \"...\"}` 形式で返します\n"
            "- 日時はUTCのISO 8601(`2026-12-19T04:46:14.531Z`)です。ただし `added_at` は取り込み時の形式のままです"},
    "servers": [{"url": "/"}],
    "tags": [{"name": n, "description": d} for n, d in [
        ("認証", "ログインとトークン、バージョン確認"),
        ("作品", "作品の一覧・詳細・編集と、お気に入りなどの状態"),
        ("再生", "音声トラックと再生位置"),
        ("コレクション", "作品をまとめた自分用のリスト"),
        ("同期", "アプリのローカルキャッシュ向けの差分取得"),
        ("取り込み", "アーカイブのアップロードとinboxの取り込み"),
        ("ファイル", "作品ファイルの配信"),
    ]],
    "security": [{"bearer": []}, {"cookie": []}],
    "paths": paths,
    "components": {
        "securitySchemes": {"bearer": {"type": "http", "scheme": "bearer", "description": "`POST /api/login` に `issue_token: true` で取得。30日有効"},
            "cookie": {"type": "apiKey", "in": "cookie", "name": "session"}},
        "parameters": {"WorkId": {"name": "id", "in": "path", "required": True, "description": "作品ID", "schema": {"type": "integer"}},
            "CollectionId": {"name": "id", "in": "path", "required": True, "description": "コレクションID", "schema": {"type": "integer"}}},
        "responses": {"Unauthorized": {"description": "未認証", "content": {"application/json": {"schema": ref("Error")}}},
            "NotFound": {"description": "見つからない", "content": {"application/json": {"schema": ref("Error")}}},
            "Invalid": {"description": "リクエストが不正", "content": {"application/json": {"schema": ref("Error")}}}},
        "schemas": S,
    },
}
text = json.dumps(spec, ensure_ascii=False, indent=2) + "\n"
if "--check" in sys.argv:
    if OUT.read_text(encoding="utf-8") != text:
        sys.exit(f"{OUT} is out of date: run python3 scripts/gen-openapi.py")
else:
    OUT.write_text(text, encoding="utf-8")
