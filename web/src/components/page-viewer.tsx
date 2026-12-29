import { useCallback, useEffect, useRef, useState } from "react"
import { ChevronLeftIcon, ChevronRightIcon } from "lucide-react"
import { getDocument, GlobalWorkerOptions, type PDFDocumentProxy } from "pdfjs-dist"
import workerUrl from "pdfjs-dist/build/pdf.worker.min.mjs?url"
import { Button } from "@/components/ui/button"
import { Slider } from "@/components/ui/slider"
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog"

GlobalWorkerOptions.workerSrc = workerUrl

export type PageSource =
  | { kind: "images"; items: { src: string; name: string }[]; start: number }
  | { kind: "pdf"; src: string; name: string }

function useStored<T extends string | boolean>(key: string, init: T) {
  const [v, setV] = useState<T>(() => {
    const s = localStorage.getItem(key)
    if (s == null) return init
    return (typeof init === "boolean" ? s === "1" : s) as T
  })
  const set = useCallback(
    (n: T) => {
      localStorage.setItem(key, typeof n === "boolean" ? (n ? "1" : "0") : n)
      setV(n)
    },
    [key],
  )
  return [v, set] as const
}

function useSize() {
  const ref = useRef<HTMLDivElement>(null)
  const [size, setSize] = useState<{ w: number; h: number } | null>(null)
  useEffect(() => {
    const el = ref.current!
    const ro = new ResizeObserver(([e]) => setSize({ w: e.contentRect.width, h: e.contentRect.height }))
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  return [ref, size] as const
}

function PdfCanvas({ pdf, n, pos }: { pdf: PDFDocumentProxy; n: number; pos: string }) {
  const [ref, size] = useSize()
  useEffect(() => {
    if (!size || !size.w || !size.h) return
    let dead = false
    let cancel: (() => void) | undefined
    pdf.getPage(n).then((page) => {
      if (dead) return
      const base = page.getViewport({ scale: 1 })
      const dpr = devicePixelRatio
      const viewport = page.getViewport({ scale: Math.min(size.w / base.width, size.h / base.height) * dpr })
      const canvas = document.createElement("canvas")
      canvas.width = Math.floor(viewport.width)
      canvas.height = Math.floor(viewport.height)
      canvas.className = `size-full object-contain ${pos}`
      const task = page.render({ canvas, viewport })
      cancel = () => task.cancel()
      task.promise.then(() => !dead && ref.current?.replaceChildren(canvas), () => {})
    })
    return () => {
      dead = true
      cancel?.()
    }
  }, [pdf, n, size, ref, pos])
  return <div ref={ref} className="size-full" />
}

function Reader({ source, onClose }: { source: PageSource; onClose: () => void }) {
  const [pdf, setPdf] = useState<PDFDocumentProxy | null>(null)
  const [error, setError] = useState(false)
  const pdfKey = source.kind === "pdf" ? `pdf.page:${source.src}` : ""
  const [page, setPage] = useState(() => {
    if (source.kind === "images") return source.start
    return Math.max(0, Number(localStorage.getItem(pdfKey)) || 0)
  })
  const [layout, setLayout] = useStored<string>("reader.layout", "spread")
  const [rtl, setRtl] = useStored<boolean>("reader.rtl", true)
  const [cover, setCover] = useStored<boolean>("reader.cover", true)
  const [box, size] = useSize()
  const touchX = useRef<number | null>(null)
  const wheelAt = useRef(0)
  const pdfSrc = source.kind === "pdf" ? source.src : null

  useEffect(() => {
    if (!pdfSrc) return
    const task = getDocument({ url: pdfSrc })
    task.promise.then(setPdf, () => setError(true))
    return () => void task.destroy()
  }, [pdfSrc])

  const total = source.kind === "images" ? source.items.length : (pdf?.numPages ?? 0)
  const spread = layout === "spread" && !!size && size.w > size.h
  const clamp = useCallback((p: number) => Math.max(0, Math.min(total - 1, p)), [total])

  // first page index of the spread containing p
  const head = useCallback(
    (p: number) => {
      if (!spread) return p
      if (cover) return p === 0 ? 0 : p % 2 ? p : p - 1
      return p - (p % 2)
    },
    [spread, cover],
  )
  const start = clamp(head(page))
  const alone = !spread || (cover && start === 0) || start + 1 >= total
  const shown = alone ? [start] : [start, start + 1]

  const hasNext = start + shown.length < total
  const hasPrev = start > 0
  const step = spread && !(cover && start === 0) ? 2 : 1
  const next = () => hasNext && setPage(start + step)
  const prev = () => setPage(start === 0 ? 0 : spread && cover && start === 1 ? 0 : clamp(start - step))
  const forward = rtl ? prev : next
  const back = rtl ? next : prev

  useEffect(() => {
    if (pdfKey && total) localStorage.setItem(pdfKey, String(start))
  }, [pdfKey, start, total])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.ctrlKey || e.metaKey || e.altKey) return
      if (e.key === " " && e.target instanceof HTMLButtonElement) return
      const action = {
        ArrowLeft: rtl ? next : prev,
        ArrowRight: rtl ? prev : next,
        PageUp: prev,
        PageDown: next,
        " ": next,
        Home: () => setPage(0),
        End: () => setPage(clamp(total - 1)),
      }[e.key]
      if (!action) return
      e.preventDefault()
      e.stopPropagation()
      action()
    }
    // capture so the focused slider doesn't also move
    addEventListener("keydown", onKey, true)
    return () => removeEventListener("keydown", onKey, true)
  })

  useEffect(() => {
    if (source.kind !== "images") return
    for (const i of [start + shown.length, start + shown.length + 1]) {
      const it = source.items[i]
      if (it) new Image().src = it.src
    }
  }, [source, start, shown.length])

  const label = shown.map((p) => p + 1).join("-") + ` / ${total}`

  const slot = (p: number, i: number) => {
    // pages sit against the centre gutter in a spread
    const gutter = alone ? "justify-center" : (i === 0) === rtl ? "justify-start" : "justify-end"
    const pos = alone ? "" : gutter === "justify-start" ? "object-left" : "object-right"
    return (
      <div key={p} className={`flex min-w-0 flex-1 items-center ${gutter}`}>
        {source.kind === "images" ? (
          <img
            src={source.items[p].src}
            alt={source.items[p].name}
            className={`size-full object-contain ${pos}`}
          />
        ) : (
          pdf && <PdfCanvas pdf={pdf} n={p + 1} pos={pos} />
        )}
      </div>
    )
  }

  const zone = (side: "left" | "right", onClick: () => void) => (
    <button
      type="button"
      tabIndex={-1}
      aria-hidden
      onClick={onClick}
      className={`group absolute inset-y-0 flex w-[30%] cursor-pointer items-center px-2 outline-none ${side === "left" ? "left-0 justify-start" : "right-0 justify-end"}`}
    >
      <span className="rounded-full bg-secondary p-2 text-secondary-foreground opacity-0 transition-opacity group-hover:opacity-70">
        {side === "left" ? <ChevronLeftIcon className="size-5" /> : <ChevronRightIcon className="size-5" />}
      </span>
    </button>
  )
  const canLeft = rtl ? hasNext : hasPrev
  const canRight = rtl ? hasPrev : hasNext
  const toggle = (on: boolean, label: string, onClick: () => void, disabled = false) => (
    <Button variant={on ? "secondary" : "outline"} size="xs" aria-pressed={on} disabled={disabled} onClick={onClick}>
      {label}
    </Button>
  )

  return (
    <>
      <div
        ref={box}
        className="relative min-h-0 touch-pan-y overflow-hidden"
        onTouchStart={(e) => (touchX.current = e.touches.length === 1 ? e.touches[0].clientX : null)}
        onTouchEnd={(e) => {
          if (touchX.current == null) return
          const dx = e.changedTouches[0].clientX - touchX.current
          touchX.current = null
          if (Math.abs(dx) < 50) return
          // swiping right turns the page back in LTR, forward in RTL
          ;(dx > 0 === rtl ? next : prev)()
        }}
        onWheel={(e) => {
          if (e.ctrlKey || !e.deltaY) return
          // one page per scroll gesture, ignoring trackpad momentum
          const idle = e.timeStamp - wheelAt.current > 150
          wheelAt.current = e.timeStamp
          if (idle) (e.deltaY > 0 ? next : prev)()
        }}
      >
        {error ? (
          <div className="grid size-full place-items-center text-sm text-muted-foreground">PDFを読み込めませんでした</div>
        ) : total === 0 ? (
          <div className="grid size-full place-items-center text-sm text-muted-foreground">読み込み中...</div>
        ) : (
          <div className={`flex size-full ${rtl ? "flex-row-reverse" : ""}`}>{shown.map(slot)}</div>
        )}
        {canLeft && zone("left", back)}
        {canRight && zone("right", forward)}
      </div>
      <div className="space-y-2">
        {total > 1 && (
          <div className={`px-2 ${rtl ? "-scale-x-100" : ""}`}>
            <Slider
              aria-label="ページ"
              min={0}
              max={total - 1}
              step={1}
              value={[start]}
              onValueChange={(v) => setPage(Array.isArray(v) ? v[0] : v)}
            />
          </div>
        )}
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
        <span className="min-w-0 truncate text-muted-foreground">
          {label} · {source.kind === "pdf" ? source.name : source.items[start]?.name}
        </span>
        <div className="ml-auto flex flex-wrap items-center gap-1">
          <Button variant="outline" size="icon-xs" disabled={!canLeft} onClick={back} aria-label={rtl ? "次へ" : "前へ"}>
            <ChevronLeftIcon />
          </Button>
          <Button variant="outline" size="icon-xs" disabled={!canRight} onClick={forward} aria-label={rtl ? "前へ" : "次へ"}>
            <ChevronRightIcon />
          </Button>
          {toggle(layout === "spread", "見開き", () => setLayout(layout === "spread" ? "single" : "spread"))}
          {toggle(rtl, "右開き", () => setRtl(!rtl))}
          {toggle(cover, "表紙単独", () => setCover(!cover), !spread)}
          <Button variant="outline" size="xs" onClick={onClose}>閉じる</Button>
        </div>
        </div>
      </div>
    </>
  )
}

export function PageViewer({ source, onClose }: { source: PageSource | null; onClose: () => void }) {
  return (
    <Dialog open={source != null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent
        showCloseButton={false}
        className="h-dvh max-w-none grid-cols-[minmax(0,1fr)] grid-rows-[minmax(0,1fr)_auto] gap-2 overflow-hidden rounded-none p-2 sm:max-w-none"
      >
        <DialogTitle className="sr-only">{source?.kind === "pdf" ? source.name : "ページビューア"}</DialogTitle>
        <DialogDescription className="sr-only">見開き対応のページビューア</DialogDescription>
        {source && <Reader source={source} onClose={onClose} />}
      </DialogContent>
    </Dialog>
  )
}
