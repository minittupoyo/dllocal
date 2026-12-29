import { useEffect, useRef } from "react"
import { ChevronLeftIcon, ChevronRightIcon } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog"
import { basename, type Kind } from "@/lib/media"

export type ViewItem = { src: string; name: string; kind: Kind }

type Props = {
  items: ViewItem[]
  index: number | null
  onIndex: (i: number | null) => void
}

export function MediaViewer({ items, index, onIndex }: Props) {
  const open = index != null && items[index] != null
  const item = open ? items[index!] : null
  const touchX = useRef<number | null>(null)
  const video = useRef<HTMLVideoElement>(null)
  const hasPrev = open && index! > 0
  const hasNext = open && index! < items.length - 1
  const prev = () => hasPrev && onIndex(index! - 1)
  const next = () => hasNext && onIndex(index! + 1)

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return
      if (e.ctrlKey || e.metaKey || e.altKey) return
      e.preventDefault()
      e.stopPropagation()
      const right = e.key === "ArrowRight"
      if (e.shiftKey) (right ? next : prev)()
      else if (video.current) video.current.currentTime += right ? 5 : -5
    }
    // capture so the native controls don't seek twice
    addEventListener("keydown", onKey, true)
    return () => removeEventListener("keydown", onKey, true)
  })

  return (
    <Dialog open={open} onOpenChange={(o) => !o && onIndex(null)}>
      <DialogContent
        showCloseButton={false}
        className="h-dvh max-w-none grid-cols-[minmax(0,1fr)] grid-rows-[minmax(0,1fr)_auto] gap-2 overflow-hidden rounded-none p-2 sm:max-w-none"
      >
        <DialogTitle className="sr-only">{item?.name}</DialogTitle>
        <DialogDescription className="sr-only">動画ビューア</DialogDescription>
        {item && (
          <>
            <div
              className="min-h-0 touch-pan-y overflow-hidden"
              onTouchStart={(e) => {
                // leave drags on the seek bar to the native controls
                const onControls = e.currentTarget.getBoundingClientRect().bottom - e.touches[0].clientY < 80
                touchX.current = e.touches.length === 1 && !onControls ? e.touches[0].clientX : null
              }}
              onTouchEnd={(e) => {
                if (touchX.current == null) return
                const dx = e.changedTouches[0].clientX - touchX.current
                touchX.current = null
                if (Math.abs(dx) >= 50) (dx < 0 ? next : prev)()
              }}
            >
              <video ref={video} key={item.src} src={item.src} controls autoPlay className="size-full rounded object-contain" />
            </div>
            <div className="flex items-center gap-2 text-xs">
              <span className="min-w-0 flex-1 truncate text-muted-foreground">
                {index! + 1}/{items.length} · {basename(item.name)}
              </span>
              {items.length > 1 && (
                <>
                  <Button variant="outline" size="icon-xs" disabled={!hasPrev} onClick={prev} aria-label="前へ" title="前へ (Shift+←)">
                    <ChevronLeftIcon />
                  </Button>
                  <Button variant="outline" size="icon-xs" disabled={!hasNext} onClick={next} aria-label="次へ" title="次へ (Shift+→)">
                    <ChevronRightIcon />
                  </Button>
                </>
              )}
              <Button variant="outline" size="xs" onClick={() => onIndex(null)}>閉じる</Button>
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}
