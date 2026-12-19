import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react"
import { FolderInputIcon, LibraryBigIcon, SearchIcon, UploadIcon, XIcon } from "lucide-react"
import { useSearchParams } from "react-router"
import { HeaderActions } from "@/components/header-actions"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { WorkCard, WorkCardSkeleton } from "@/components/work-card"
import type { Work } from "@/lib/api"
import { useLibrary } from "@/lib/library"

const SORTS = [
  { value: "added", label: "追加順" },
  { value: "title", label: "タイトル" },
  { value: "maker", label: "サークル" },
  { value: "release", label: "販売日" },
]
const AGES = [
  { value: "all", label: "すべて" },
  { value: "全年齢", label: "全年齢" },
  { value: "R-15", label: "R-15" },
  { value: "R-18", label: "R-18" },
]
const typeOf = (w: Work) => w.work_type || "未分類"
const cmp = (a: string | null, b: string | null) => (a ?? "").localeCompare(b ?? "", "ja")

export const LIBRARY_STATE_KEY = "library.search"
const SCROLL_KEY = "library.scroll"

export default function LibraryPage() {
  const { works, scan, pickFiles } = useLibrary()
  const [params, setParams] = useSearchParams()
  const query = params.get("q") ?? ""
  const sort = params.get("sort") ?? "added"
  const age = params.get("age") ?? "all"
  const type = params.get("type") ?? ""
  const searchInput = useRef<HTMLInputElement>(null)
  const [text, setText] = useState(query)
  const composing = useRef(false)

  useEffect(() => {
    if (!composing.current) setText(query)
  }, [query])

  const set = (k: string, v: string, def = "") =>
    setParams(
      (p) => {
        v && v !== def ? p.set(k, v) : p.delete(k)
        return p
      },
      { replace: true },
    )

  useEffect(() => {
    sessionStorage.setItem(LIBRARY_STATE_KEY, params.toString())
  }, [params])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key === "k") {
        e.preventDefault()
        searchInput.current?.focus()
      }
    }
    addEventListener("keydown", onKey)
    return () => {
      removeEventListener("keydown", onKey)
      sessionStorage.setItem(SCROLL_KEY, String(scrollY))
    }
  }, [])

  const restored = useRef(false)
  useLayoutEffect(() => {
    if (works && !restored.current) {
      restored.current = true
      scrollTo(0, Number(sessionStorage.getItem(SCROLL_KEY) ?? 0))
    }
  }, [works])

  const matched = useMemo(() => {
    const q = query.trim().toLowerCase()
    return (works ?? []).filter(
      (w) =>
        (age === "all" || w.age === age) &&
        (!q || [w.title, w.maker, w.product_id, ...w.genres, ...Object.values(w.creators).flat()].some((s) => s?.toLowerCase().includes(q))),
    )
  }, [works, query, age])

  const types = useMemo(() => {
    const counts = new Map<string, number>()
    for (const w of matched) counts.set(typeOf(w), (counts.get(typeOf(w)) ?? 0) + 1)
    if (type && !counts.has(type)) counts.set(type, 0)
    return [...counts.entries()].sort((a, b) => b[1] - a[1] || cmp(a[0], b[0]))
  }, [matched, type])

  const visible = useMemo(() => {
    const list = type ? matched.filter((w) => typeOf(w) === type) : [...matched]
    const by: Record<string, (a: Work, b: Work) => number> = {
      added: (a, b) => b.added_at.localeCompare(a.added_at),
      title: (a, b) => cmp(a.title, b.title),
      maker: (a, b) => cmp(a.maker, b.maker) || cmp(a.title, b.title),
      release: (a, b) => (b.release_date ?? "").localeCompare(a.release_date ?? ""),
    }
    return list.sort(by[sort] ?? by.added)
  }, [matched, type, sort])

  return (
    <>
      <header className="top-0 z-30 border-b bg-background/80 backdrop-blur sm:sticky">
        <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-2 px-3 py-2.5 sm:px-4 sm:py-3">
          <div className="mr-2 flex items-center gap-2 font-semibold max-sm:order-1">
            <LibraryBigIcon className="size-5" />
            DLlocal
          </div>
          <div className="relative order-3 w-full sm:order-none sm:w-auto sm:min-w-48 sm:max-w-md sm:flex-1">
            <SearchIcon className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
            <Input
              ref={searchInput}
              value={text}
              onChange={(e) => {
                setText(e.target.value)
                if (!composing.current) set("q", e.target.value)
              }}
              onCompositionStart={() => (composing.current = true)}
              onCompositionEnd={(e) => {
                composing.current = false
                set("q", e.currentTarget.value)
              }}
              placeholder="タイトル・サークル・ID・ジャンル  (Ctrl+K)"
              className="pr-8 pl-8"
              aria-label="検索"
            />
            {text && (
              <button
                type="button"
                onClick={() => {
                  setText("")
                  set("q", "")
                }}
                aria-label="検索をクリア"
                className="absolute top-1/2 right-2 -translate-y-1/2 text-muted-foreground hover:text-foreground"
              >
                <XIcon className="size-4" />
              </button>
            )}
          </div>
          <Select items={AGES} value={age} onValueChange={(v) => v && set("age", v, "all")}>
            <SelectTrigger aria-label="年齢区分" className="max-sm:order-4 max-sm:flex-1"><SelectValue /></SelectTrigger>
            <SelectContent>
              {AGES.map((a) => <SelectItem key={a.value} value={a.value}>{a.label}</SelectItem>)}
            </SelectContent>
          </Select>
          <Select items={SORTS} value={sort} onValueChange={(v) => v && set("sort", v, "added")}>
            <SelectTrigger aria-label="並び替え" className="max-sm:order-4 max-sm:flex-1"><SelectValue /></SelectTrigger>
            <SelectContent>
              {SORTS.map((s) => <SelectItem key={s.value} value={s.value}>{s.label}</SelectItem>)}
            </SelectContent>
          </Select>
          <div className="ml-auto flex items-center gap-1 sm:gap-2 max-sm:order-2">
            <Button variant="outline" onClick={scan} title="data/inbox 内のzipを取り込む">
              <FolderInputIcon />
              <span className="hidden sm:inline">inbox取込</span>
            </Button>
            <Button onClick={pickFiles}>
              <UploadIcon />
              <span className="hidden sm:inline">zipを追加</span>
            </Button>
            <HeaderActions />
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-7xl px-3 py-4 sm:px-4 sm:py-6">
        {types.length > 1 || type ? (
          <div className="-mx-3 mb-4 flex gap-2 overflow-x-auto px-3 pb-1 sm:mx-0 sm:flex-wrap sm:px-0" role="tablist" aria-label="作品タイプ">
            <TypeChip active={!type} onClick={() => set("type", "")} label="すべて" count={matched.length} />
            {types.map(([t, n]) => (
              <TypeChip key={t} active={type === t} onClick={() => set("type", t)} label={t} count={n} />
            ))}
          </div>
        ) : null}
        {works && (
          <p className="mb-4 text-sm text-muted-foreground">
            {visible.length === works.length ? `${works.length} 作品` : `${visible.length} / ${works.length} 作品`}
          </p>
        )}
        {works === null ? (
          <Grid>{Array.from({ length: 12 }, (_, i) => <WorkCardSkeleton key={i} />)}</Grid>
        ) : works.length === 0 ? (
          <button
            type="button"
            onClick={pickFiles}
            className="mx-auto flex w-full max-w-xl flex-col items-center gap-3 rounded-2xl border-2 border-dashed p-16 text-center text-muted-foreground transition hover:border-foreground/40 hover:text-foreground"
          >
            <UploadIcon className="size-8" />
            <span className="text-base font-medium text-foreground">zipをドロップして追加</span>
            <span className="text-sm">DLsiteからダウンロードしたzipを展開し、メタデータを自動取得します</span>
          </button>
        ) : visible.length === 0 ? (
          <p className="py-20 text-center text-muted-foreground">該当する作品がありません</p>
        ) : (
          <Grid>{visible.map((w) => <WorkCard key={w.id} work={w} />)}</Grid>
        )}
      </main>
    </>
  )
}

function TypeChip({ active, label, count, onClick }: { active: boolean; label: string; count: number; onClick: () => void }) {
  return (
    <button
      type="button"
      role="tab"
      aria-selected={active}
      onClick={onClick}
      className={`inline-flex shrink-0 items-center gap-1.5 rounded-full border px-3 py-1 text-sm transition max-sm:py-1.5 ${
        active ? "border-primary bg-primary text-primary-foreground" : "hover:bg-muted"
      }`}
    >
      {label}
      <span className={`text-xs ${active ? "opacity-80" : "text-muted-foreground"}`}>{count}</span>
    </button>
  )
}

function Grid({ children }: { children: React.ReactNode }) {
  return <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-4 lg:grid-cols-4 xl:grid-cols-5">{children}</div>
}
