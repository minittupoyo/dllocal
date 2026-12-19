import { useState } from "react"
import {
  GaugeIcon,
  PauseIcon,
  PlayIcon,
  Repeat1Icon,
  RepeatIcon,
  SkipBackIcon,
  SkipForwardIcon,
  Volume2Icon,
  VolumeXIcon,
  XIcon,
} from "lucide-react"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Slider } from "@/components/ui/slider"
import { formatTime } from "@/lib/media"
import { usePlayer, usePlayerTime } from "@/lib/player"
import { BLUR_CLASS, useBlur } from "@/lib/settings"

const RATES = [0.75, 1, 1.25, 1.5, 2]

export function PlayerBar() {
  const p = usePlayer()
  const { time, duration } = usePlayerTime()
  const [drag, setDrag] = useState<number | null>(null)
  const blur = useBlur(p.track?.age ?? null)
  if (!p.track) return null
  const shown = drag ?? time
  const LoopIcon = p.loop === "one" ? Repeat1Icon : RepeatIcon

  return (
    <div className="fixed inset-x-0 bottom-0 z-40 border-t bg-background/95 pb-[env(safe-area-inset-bottom)] backdrop-blur">
      <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-x-4 gap-y-1 px-4 py-2 sm:flex-nowrap">
        <div className="flex min-w-0 flex-1 items-center gap-3 sm:w-64 sm:flex-none">
          {p.track.cover ? (
            <div className="size-10 shrink-0 overflow-hidden rounded bg-muted">
              <img src={p.track.cover} alt="" className={`size-full object-cover ${blur ? BLUR_CLASS : ""}`} />
            </div>
          ) : (
            <div className="size-10 shrink-0 rounded bg-muted" />
          )}
          <div className="min-w-0">
            <div className="truncate text-sm font-medium">{p.track.title}</div>
            <div className="truncate text-xs text-muted-foreground">
              {p.track.work} · {p.index + 1}/{p.queue.length}
            </div>
          </div>
        </div>

        <div className="flex items-center gap-0.5 sm:gap-1">
          <Button variant="ghost" size="icon" onClick={p.prev} aria-label="前へ"><SkipBackIcon /></Button>
          <Button size="icon-lg" className="rounded-full" onClick={p.toggle} aria-label={p.playing ? "一時停止" : "再生"}>
            {p.playing ? <PauseIcon /> : <PlayIcon />}
          </Button>
          <Button variant="ghost" size="icon" onClick={p.next} aria-label="次へ"><SkipForwardIcon /></Button>
        </div>

        <div className="order-last flex w-full items-center gap-2 text-xs text-muted-foreground tabular-nums sm:order-none sm:flex-1">
          <span className="w-10 text-right">{formatTime(shown)}</span>
          <Slider
            aria-label="シーク"
            min={0}
            max={duration || 1}
            step={0.5}
            value={[Math.min(shown, duration || 1)]}
            onValueChange={(v) => setDrag(Array.isArray(v) ? v[0] : v)}
            onValueCommitted={(v) => {
              p.seek(Array.isArray(v) ? v[0] : v)
              setDrag(null)
            }}
          />
          <span className="w-10">{formatTime(duration)}</span>
        </div>

        <div className="flex items-center gap-1 max-sm:contents">
          <Button
            className="max-sm:hidden"
            variant={p.loop === "off" ? "ghost" : "secondary"}
            size="icon"
            onClick={p.cycleLoop}
            aria-label="リピート"
            title={{ off: "リピートなし", all: "全曲リピート", one: "1曲リピート" }[p.loop]}
          >
            <LoopIcon />
          </Button>
          <DropdownMenu>
            <DropdownMenuTrigger render={<Button variant="ghost" size="sm" className="max-sm:hidden" aria-label="再生速度" />}>
              <GaugeIcon /> {p.rate}x
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" side="top">
              <DropdownMenuRadioGroup value={String(p.rate)} onValueChange={(v) => p.setRate(Number(v))}>
                {RATES.map((r) => (
                  <DropdownMenuRadioItem key={r} value={String(r)}>{r}x</DropdownMenuRadioItem>
                ))}
              </DropdownMenuRadioGroup>
            </DropdownMenuContent>
          </DropdownMenu>
          <div className="hidden w-28 items-center gap-2 md:flex">
            <button
              type="button"
              aria-label="ミュート"
              onClick={() => p.setVolume(p.volume ? 0 : 1)}
              className="text-muted-foreground hover:text-foreground"
            >
              {p.volume ? <Volume2Icon className="size-4" /> : <VolumeXIcon className="size-4" />}
            </button>
            <Slider
              aria-label="音量"
              min={0}
              max={1}
              step={0.01}
              value={[p.volume]}
              onValueChange={(v) => p.setVolume(Array.isArray(v) ? v[0] : v)}
            />
          </div>
          <Button variant="ghost" size="icon" className="max-sm:order-2 max-sm:-mr-2" onClick={p.stop} aria-label="プレイヤーを閉じる"><XIcon /></Button>
        </div>
      </div>
    </div>
  )
}
