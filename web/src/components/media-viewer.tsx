import { useEffect, useRef } from "react"
import { ChevronLeftIcon, ChevronRightIcon } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog"
import type { Kind } from "@/lib/media"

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

  useEffect(() => {
    if (index == null) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "ArrowRight") onIndex(Math.min(items.length - 1, index + 1))
      else if (e.key === "ArrowLeft") onIndex(Math.max(0, index - 1))
    }
    addEventListener("keydown", onKey)
    return () => removeEventListener("keydown", onKey)
  }, [index, items.length, onIndex])

  // preload the next image
  useEffect(() => {
    const n = index != null ? items[index + 1] : null
    if (n?.kind === "image") new Image().src = n.src
  }, [index, items])

  return (
    <Dialog open={open} onOpenChange={(o) => !o && onIndex(null)}>
      <DialogContent className="h-[92svh] grid-rows-[minmax(0,1fr)_auto] gap-2 p-2 sm:max-w-[min(96vw,1400px)]">
        <DialogTitle className="sr-only">{item?.name}</DialogTitle>
        <DialogDescription className="sr-only">メディアビューア</DialogDescription>
        {item && (
          <>
            <div
              className="relative min-h-0 touch-pan-y overflow-hidden"
              onTouchStart={(e) => (touchX.current = e.touches[0].clientX)}
              onTouchEnd={(e) => {
                const dx = e.changedTouches[0].clientX - (touchX.current ?? 0)
                touchX.current = null
                if (Math.abs(dx) < 50) return
                if (dx < 0) onIndex(Math.min(items.length - 1, index! + 1))
                else onIndex(Math.max(0, index! - 1))
              }}
            >
              {item.kind === "video" ? (
                <video key={item.src} src={item.src} controls autoPlay className="size-full rounded object-contain" />
              ) : (
                <img key={item.src} src={item.src} alt={item.name} className="size-full object-contain" />
              )}
              {index! > 0 && (
                <Button
                  variant="secondary"
                  size="icon-lg"
                  className="absolute top-1/2 left-1 -translate-y-1/2 rounded-full opacity-80"
                  onClick={() => onIndex(index! - 1)}
                  aria-label="前へ"
                >
                  <ChevronLeftIcon />
                </Button>
              )}
              {index! < items.length - 1 && (
                <Button
                  variant="secondary"
                  size="icon-lg"
                  className="absolute top-1/2 right-1 -translate-y-1/2 rounded-full opacity-80"
                  onClick={() => onIndex(index! + 1)}
                  aria-label="次へ"
                >
                  <ChevronRightIcon />
                </Button>
              )}
            </div>
            <div className="truncate text-center text-xs text-muted-foreground">
              {item.name} · {index! + 1}/{items.length}
            </div>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}
