import { useCallback, useEffect, useMemo, useState } from "react"
import {
  ChevronLeftIcon,
  ChevronRightIcon,
  DownloadIcon,
  ExternalLinkIcon,
  FileIcon,
  FileTextIcon,
  FilmIcon,
  FolderIcon,
  HeadphonesIcon,
  ImageIcon,
  MoreHorizontalIcon,
  MusicIcon,
  PauseIcon,
  PlayIcon,
  RefreshCwIcon,
  Trash2Icon,
  PencilIcon,
} from "lucide-react"
import { Link, useNavigate, useParams, useSearchParams } from "react-router"
import { toast } from "sonner"
import { MediaViewer, type ViewItem } from "@/components/media-viewer"
import { TextViewer } from "@/components/text-viewer"
import { HeaderActions } from "@/components/header-actions"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { api, dlsiteUrl, formatSize, type WorkDetail } from "@/lib/api"
import { useLibrary } from "@/lib/library"
import { basename, dirname, fileUrl, kindOf, naturalCompare, stripExt, type Kind } from "@/lib/media"
import { usePlayer, type Track } from "@/lib/player"
import { BLUR_CLASS, useBlur } from "@/lib/settings"
import { LIBRARY_STATE_KEY } from "@/pages/library-page"

type F = { path: string; size: number; kind: Kind }
const ROLES: Record<string, string> = {
  voice_by: "声優",
  created_by: "制作",
  scenario_by: "シナリオ",
  illust_by: "イラスト",
  music_by: "音楽",
  author: "作者",
  directed_by: "監督",
  original_illust: "原画",
  others_by: "その他",
}
const roleOrder = (r: string) => {
  const i = Object.keys(ROLES).indexOf(r)
  return i < 0 ? 99 : i
}
const KIND_ICON = { audio: MusicIcon, video: FilmIcon, image: ImageIcon, text: FileTextIcon, other: FileIcon }

export default function WorkPage() {
  const id = Number(useParams().id)
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const dir = params.get("dir") ?? ""
  const { works, reload } = useLibrary()
  const player = usePlayer()
  const [work, setWork] = useState<WorkDetail | null>(null)
  const [missing, setMissing] = useState(false)
  const [busy, setBusy] = useState(false)
  const [editing, setEditing] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [textFile, setTextFile] = useState<string | null>(null)
  const [revealed, setRevealed] = useState(false)
  const blurCover = useBlur(work?.age ?? null) && !revealed
  const [viewer, setViewer] = useState<{ kind: "image" | "video"; index: number } | null>(null)

  const fetchWork = useCallback(
    () =>
      api.get(id).then(setWork).catch(() => setMissing(true)),
    [id],
  )
  useEffect(() => {
    setWork(null)
    setMissing(false)
    setRevealed(false)
    scrollTo(0, 0)
    fetchWork()
  }, [fetchWork])

  const files = useMemo<F[]>(
    () =>
      (work?.files ?? [])
        .map((f) => ({ ...f, kind: kindOf(f.path) }))
        .sort((a, b) => naturalCompare(a.path, b.path)),
    [work],
  )

  const { folders, here } = useMemo(() => {
    const prefix = dir ? dir + "/" : ""
    const folders = new Map<string, number>()
    const here: F[] = []
    for (const f of files) {
      if (!f.path.startsWith(prefix)) continue
      const rest = f.path.slice(prefix.length)
      const i = rest.indexOf("/")
      if (i < 0) here.push(f)
      else folders.set(rest.slice(0, i), (folders.get(rest.slice(0, i)) ?? 0) + 1)
    }
    return { folders: [...folders.entries()], here }
  }, [files, dir])

  const url = (p: string) => fileUrl(id, p)
  const trackOf = (p: string): Track => ({
    src: url(p),
    title: stripExt(basename(p)),
    work: work!.title,
    cover: work!.cover_url,
    age: work!.age,
  })
  const audioIn = (d: string) => files.filter((f) => f.kind === "audio" && dirname(f.path) === d).map((f) => f.path)
  const firstAudioDir = files.find((f) => f.kind === "audio")
  const images: ViewItem[] = files.filter((f) => f.kind === "image").map((f) => ({ src: url(f.path), name: f.path, kind: "image" }))
  const videos: ViewItem[] = files.filter((f) => f.kind === "video").map((f) => ({ src: url(f.path), name: f.path, kind: "video" }))

  function playFrom(path: string) {
    const list = audioIn(dirname(path))
    if (player.track?.src === url(path)) return player.toggle()
    player.play(list.map(trackOf), list.indexOf(path))
  }
  function startListening() {
    const d = audioIn(dir).length ? dir : dirname(firstAudioDir!.path)
    player.play(audioIn(d).map(trackOf), 0)
  }
  function open(f: F) {
    if (f.kind === "audio") playFrom(f.path)
    else if (f.kind === "image") setViewer({ kind: "image", index: images.findIndex((i) => i.name === f.path) })
    else if (f.kind === "text") setTextFile(f.path)
    else if (f.kind === "video") setViewer({ kind: "video", index: videos.findIndex((i) => i.name === f.path) })
  }

  const goDir = (d: string) =>
    setParams(d ? { dir: d } : {})
  const backTo = "/?" + (sessionStorage.getItem(LIBRARY_STATE_KEY) ?? "")
  const filterLink = (q: string) => `/?q=${encodeURIComponent(q)}`

  async function run(fn: () => Promise<unknown>, success: string) {
    setBusy(true)
    try {
      await fn()
      await Promise.all([fetchWork(), reload()])
      toast.success(success)
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const sameMaker = useMemo(
    () => (work?.maker ? (works ?? []).filter((w) => w.maker === work.maker && w.id !== id) : []),
    [works, work, id],
  )
  const crumbs = dir ? dir.split("/") : []

  return (
    <>
      <header className="sticky top-0 z-30 border-b bg-background/80 backdrop-blur">
        <div className="mx-auto flex max-w-4xl items-center gap-2 px-4 py-3">
          <Button variant="ghost" render={<Link to={backTo} />}>
            <ChevronLeftIcon /> 戻る
          </Button>
          <div className="ml-auto flex items-center"><HeaderActions /></div>
        </div>
      </header>

      <main className="mx-auto max-w-4xl space-y-4 px-4 py-6">
        {missing ? (
          <p className="py-20 text-center text-muted-foreground">作品が見つかりません</p>
        ) : !work ? (
          <div className="h-56 animate-pulse rounded-xl bg-muted" />
        ) : (
          <>
            <section className="flex flex-col gap-4 rounded-xl bg-card p-4 ring-1 ring-foreground/10 sm:flex-row">
              <button
                type="button"
                disabled={!blurCover}
                onClick={() => setRevealed(true)}
                aria-label={blurCover ? "表紙を表示" : undefined}
                className="relative aspect-[4/3] w-full shrink-0 self-start overflow-hidden rounded-lg bg-muted sm:w-60"
              >
                {work.cover_url && (
                  <img src={work.cover_url} alt="" className={`size-full object-cover ${blurCover ? BLUR_CLASS : ""}`} />
                )}
                {blurCover && (
                  <span className="absolute inset-0 grid place-items-center text-xs font-medium text-white [text-shadow:0_1px_4px_#000]">
                    タップで表示
                  </span>
                )}
              </button>
              <div className="flex min-w-0 flex-1 flex-col gap-2">
                <div className="flex items-start gap-2">
                  <h1 className="flex-1 text-lg leading-snug font-semibold">{work.title}</h1>
                  <DropdownMenu>
                    <DropdownMenuTrigger render={<Button variant="ghost" size="icon" aria-label="メニュー" />}>
                      <MoreHorizontalIcon />
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="end">
                      <DropdownMenuItem onClick={() => setEditing(true)}>
                        <PencilIcon /> 編集
                      </DropdownMenuItem>
                      <DropdownMenuItem
                        disabled={!work.product_id || busy}
                        onClick={() => run(() => api.refresh(id), "DLsiteから取得しました")}
                      >
                        <RefreshCwIcon /> DLsiteから再取得
                      </DropdownMenuItem>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem variant="destructive" onClick={() => setConfirmDelete(true)}>
                        <Trash2Icon /> 削除
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </div>
                <div className="flex flex-wrap items-center gap-x-3 text-sm">
                  {work.maker && (
                    <Link to={filterLink(work.maker)} className="text-primary hover:underline">{work.maker}</Link>
                  )}
                  {work.product_id && (
                    <a
                      href={dlsiteUrl(work.product_id)}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="inline-flex items-center gap-1 text-primary hover:underline"
                    >
                      DLsiteで開く <ExternalLinkIcon className="size-3.5" />
                    </a>
                  )}
                  {work.product_id && <span className="font-mono text-xs text-muted-foreground">{work.product_id}</span>}
                </div>
                {!work.meta_fetched && (
                  <p className="rounded-lg bg-muted p-2 text-xs text-muted-foreground">
                    メタデータ未取得です。「…」→「編集」で作品IDを入力し、再取得してください。
                  </p>
                )}
                {Object.keys(work.creators).length > 0 && (
                  <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-0.5 text-sm">
                    {Object.entries(work.creators)
                      .sort(([a], [b]) => roleOrder(a) - roleOrder(b))
                      .map(([role, names]) => (
                        <div key={role} className="contents">
                          <dt className="text-muted-foreground">{ROLES[role] ?? role}</dt>
                          <dd className="flex flex-wrap gap-x-2">
                            {names.map((n) => (
                              <Link key={n} to={filterLink(n)} className="text-primary hover:underline">{n}</Link>
                            ))}
                          </dd>
                        </div>
                      ))}
                  </dl>
                )}
                {work.genres.length > 0 && (
                  <div className="flex flex-wrap gap-1.5">
                    {work.genres.map((g) => (
                      <Badge key={g} variant="outline" render={<Link to={filterLink(g)} />}>{g}</Badge>
                    ))}
                  </div>
                )}
                {work.description && (
                  <p className="line-clamp-3 text-sm leading-relaxed text-muted-foreground">{work.description}</p>
                )}
                <div className="mt-auto flex flex-wrap items-end justify-between gap-3 pt-2 max-sm:flex-col max-sm:items-stretch">
                  <div className="space-y-1 text-xs text-muted-foreground">
                    <div className="flex flex-wrap gap-1.5">
                      {work.work_type && <Badge variant="secondary">{work.work_type}</Badge>}
                      {work.age && <Badge variant={work.age === "全年齢" ? "secondary" : "destructive"}>{work.age}</Badge>}
                    </div>
                    <div>{work.release_date && `${work.release_date} 発売 · `}{formatSize(work.size)}</div>
                  </div>
                  <div className="flex w-full gap-2 sm:w-auto [&>button]:flex-1 sm:[&>button]:flex-none">
                    {images.length > 0 && (
                      <Button variant="outline" onClick={() => setViewer({ kind: "image", index: 0 })}>
                        <ImageIcon /> 画像を見る
                      </Button>
                    )}
                    {firstAudioDir && (
                      <Button onClick={startListening}>
                        <HeadphonesIcon /> はじめから聴く
                      </Button>
                    )}
                  </div>
                </div>
              </div>
            </section>

            <section className="overflow-hidden rounded-xl bg-card ring-1 ring-foreground/10">
              <nav className="flex min-w-0 flex-wrap items-center gap-x-1 gap-y-0.5 border-b px-4 py-2.5 text-sm" aria-label="パンくず">
                <button
                  type="button"
                  onClick={() => goDir("")}
                  className={`inline-flex shrink-0 items-center gap-1.5 hover:underline ${dir ? "text-muted-foreground" : "font-medium"}`}
                >
                  <FolderIcon className="size-4" /> 作品トップ
                </button>
                {crumbs.map((c, i) => (
                  <span key={i} className="inline-flex min-w-0 items-center gap-1">
                    <ChevronRightIcon className="size-3.5 shrink-0 text-muted-foreground" />
                    <button
                      type="button"
                      onClick={() => goDir(crumbs.slice(0, i + 1).join("/"))}
                      title={c}
                      className={`max-w-[11rem] truncate hover:underline sm:max-w-xs ${i === crumbs.length - 1 ? "font-medium" : "text-muted-foreground"}`}
                    >
                      {c}
                    </button>
                  </span>
                ))}
              </nav>
              {folders.length === 0 && here.length === 0 ? (
                <p className="p-6 text-center text-sm text-muted-foreground">ファイルがありません</p>
              ) : (
                <ul className="divide-y">
                  {folders.map(([name, count]) => (
                    <li key={name}>
                      <button
                        type="button"
                        onClick={() => goDir(dir ? `${dir}/${name}` : name)}
                        className="flex w-full items-center gap-3 px-4 py-3 text-left hover:bg-muted"
                      >
                        <FolderIcon className="size-8 shrink-0 fill-amber-300 text-amber-400" />
                        <div className="min-w-0">
                          <div className="truncate text-sm font-medium" title={name}>{name}</div>
                          <div className="text-xs text-muted-foreground">{count}項目</div>
                        </div>
                      </button>
                    </li>
                  ))}
                  {here.map((f) => {
                    const current = f.kind === "audio" && player.track?.src === url(f.path)
                    const Icon = KIND_ICON[f.kind]
                    const body = (
                      <>
                        <span className="grid size-8 shrink-0 place-items-center text-muted-foreground">
                          {current ? (
                            player.playing ? <PauseIcon className="size-5 text-primary" /> : <PlayIcon className="size-5 text-primary" />
                          ) : (
                            <Icon className="size-5" />
                          )}
                        </span>
                        <div className="min-w-0 flex-1">
                          <div
                            className={`truncate text-sm ${current ? "font-semibold text-primary" : "font-medium"}`}
                            title={basename(f.path)}
                          >
                            {basename(f.path)}
                          </div>
                          <div className="text-xs text-muted-foreground">{formatSize(f.size)}</div>
                        </div>
                      </>
                    )
                    const cls = "flex min-w-0 flex-1 items-center gap-3 px-4 py-3 text-left hover:bg-muted"
                    return (
                      <li key={f.path} className="flex items-center">
                        {f.kind === "other" ? (
                          <a href={url(f.path)} target="_blank" rel="noopener noreferrer" className={cls}>{body}</a>
                        ) : (
                          <button type="button" onClick={() => open(f)} className={cls}>{body}</button>
                        )}
                        <a
                          href={url(f.path)}
                          download={basename(f.path)}
                          aria-label="ダウンロード"
                          className="shrink-0 px-4 py-3 text-muted-foreground hover:text-foreground"
                        >
                          <DownloadIcon className="size-4" />
                        </a>
                      </li>
                    )
                  })}
                </ul>
              )}
            </section>

            {sameMaker.length > 0 && (
              <section className="pt-4">
                <h2 className="mb-2 text-sm font-semibold">このサークルの作品一覧</h2>
                <ul className="divide-y overflow-hidden rounded-xl bg-card ring-1 ring-foreground/10">
                  {sameMaker.map((w) => (
                    <li key={w.id}>
                      <Link to={`/works/${w.id}`} className="flex items-center gap-3 p-3 hover:bg-muted">
                        <SmallCover src={w.cover_url} age={w.age} />
                        <div className="min-w-0">
                          <div className="line-clamp-2 text-sm font-medium">{w.title}</div>
                          {w.work_type && <Badge variant="secondary" className="mt-1">{w.work_type}</Badge>}
                        </div>
                      </Link>
                    </li>
                  ))}
                </ul>
              </section>
            )}
          </>
        )}
      </main>

      {work && (
        <EditDialog
          key={`${work.id}-${editing}`}
          open={editing}
          work={work}
          busy={busy}
          onClose={() => setEditing(false)}
          onSave={(v, refresh) =>
            run(async () => {
              await api.patch(id, v)
              if (refresh) await api.refresh(id)
              setEditing(false)
            }, refresh ? "DLsiteから取得しました" : "保存しました")
          }
        />
      )}
      <TextViewer
        src={textFile ? url(textFile) : null}
        name={textFile ?? ""}
        size={files.find((f) => f.path === textFile)?.size ?? 0}
        onClose={() => setTextFile(null)}
      />
      <MediaViewer
        items={viewer?.kind === "video" ? videos : images}
        index={viewer?.index ?? null}
        onIndex={(i) => setViewer(i == null ? null : { kind: viewer!.kind, index: i })}
      />
      <AlertDialog open={confirmDelete} onOpenChange={setConfirmDelete}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>作品を削除しますか？</AlertDialogTitle>
            <AlertDialogDescription>展開済みのファイルも削除されます。この操作は取り消せません。</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>キャンセル</AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              onClick={async () => {
                try {
                  await api.remove(id)
                  await reload()
                  toast.success("削除しました")
                  navigate(backTo, { replace: true })
                } catch (e) {
                  toast.error((e as Error).message)
                }
              }}
            >
              削除
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}

function SmallCover({ src, age }: { src: string | null; age: string | null }) {
  const blur = useBlur(age)
  return (
    <div className="size-14 shrink-0 overflow-hidden rounded bg-muted">
      {src && <img src={src} alt="" className={`size-full object-cover ${blur ? BLUR_CLASS : ""}`} />}
    </div>
  )
}

function EditDialog({
  open,
  work,
  busy,
  onClose,
  onSave,
}: {
  open: boolean
  work: WorkDetail
  busy: boolean
  onClose: () => void
  onSave: (v: { title: string; maker: string; product_id: string }, refresh: boolean) => void
}) {
  const [title, setTitle] = useState(work.title)
  const [maker, setMaker] = useState(work.maker ?? "")
  const [pid, setPid] = useState(work.product_id ?? "")
  const values = { title, maker, product_id: pid.trim().toUpperCase() }
  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>作品情報を編集</DialogTitle>
          <DialogDescription>作品IDを入力して再取得すると、DLsiteからメタデータを取得します。</DialogDescription>
        </DialogHeader>
        <div className="space-y-3">
          <div className="space-y-1.5">
            <Label htmlFor="f-title">タイトル</Label>
            <Input id="f-title" value={title} onChange={(e) => setTitle(e.target.value)} />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="f-maker">サークル</Label>
            <Input id="f-maker" value={maker} onChange={(e) => setMaker(e.target.value)} />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="f-pid">作品ID</Label>
            <Input id="f-pid" value={pid} placeholder="RJ123456" className="font-mono" onChange={(e) => setPid(e.target.value)} />
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" disabled={!pid.trim() || busy} onClick={() => onSave(values, true)}>
            <RefreshCwIcon className={busy ? "animate-spin" : ""} /> 保存してDLsiteから再取得
          </Button>
          <Button disabled={!title.trim() || busy} onClick={() => onSave(values, false)}>保存</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
