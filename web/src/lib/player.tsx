import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react"
import { toast } from "sonner"
import { shouldBlur } from "@/lib/settings"

export type Track = { src: string; title: string; work: string; cover: string | null; age: string | null }
export type LoopMode = "off" | "all" | "one"

type Player = {
  queue: Track[]
  index: number
  track: Track | undefined
  playing: boolean
  volume: number
  rate: number
  loop: LoopMode
  play: (queue: Track[], index: number) => void
  toggle: () => void
  next: () => void
  prev: () => void
  seek: (t: number) => void
  seekBy: (d: number) => void
  setVolume: (v: number) => void
  setRate: (r: number) => void
  cycleLoop: () => void
  stop: () => void
}

const PlayerCtx = createContext<Player | null>(null)
const TimeCtx = createContext({ time: 0, duration: 0 })

export const usePlayer = () => useContext(PlayerCtx)!
export const usePlayerTime = () => useContext(TimeCtx)

const num = (key: string, fallback: number) => {
  const v = Number(localStorage.getItem(key))
  return localStorage.getItem(key) !== null && isFinite(v) ? v : fallback
}

export function PlayerProvider({ children }: { children: ReactNode }) {
  const audio = useRef<HTMLAudioElement>(null)
  const [queue, setQueue] = useState<Track[]>([])
  const [index, setIndex] = useState(0)
  const [playing, setPlaying] = useState(false)
  const [time, setTime] = useState(0)
  const [duration, setDuration] = useState(0)
  const [volume, setVolumeState] = useState(() => num("player.volume", 1))
  const [rate, setRateState] = useState(() => num("player.rate", 1))
  const [loop, setLoop] = useState<LoopMode>("off")
  const track = queue[index]
  const lastSave = useRef(0)
  const resumeAt = useRef(0)

  useEffect(() => {
    const a = audio.current!
    if (!track) {
      a.removeAttribute("src")
      a.load()
      return
    }
    resumeAt.current = num(`player.pos:${track.src}`, 0)
    a.src = track.src
    a.play().catch(() => {})
  }, [track?.src]) // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    audio.current!.volume = volume
  }, [volume])
  useEffect(() => {
    audio.current!.playbackRate = rate
  }, [rate])
  useEffect(() => {
    audio.current!.loop = loop === "one"
  }, [loop])

  const play = useCallback((q: Track[], i: number) => {
    setQueue(q)
    setIndex(i)
  }, [])
  const toggle = useCallback(() => {
    const a = audio.current!
    if (a.paused) a.play().catch(() => {})
    else a.pause()
  }, [])
  const next = useCallback(() => setIndex((i) => (queue.length ? (i + 1) % queue.length : 0)), [queue.length])
  const prev = useCallback(() => {
    const a = audio.current!
    if (a.currentTime > 3) a.currentTime = 0
    else setIndex((i) => (i > 0 ? i - 1 : queue.length - 1))
  }, [queue.length])
  const seek = useCallback((t: number) => {
    audio.current!.currentTime = t
    setTime(t)
  }, [])
  const seekBy = useCallback((d: number) => {
    const a = audio.current!
    a.currentTime = Math.max(0, Math.min(a.duration || 0, a.currentTime + d))
  }, [])
  const setVolume = useCallback((v: number) => {
    setVolumeState(v)
    localStorage.setItem("player.volume", String(v))
  }, [])
  const setRate = useCallback((r: number) => {
    setRateState(r)
    localStorage.setItem("player.rate", String(r))
  }, [])
  const cycleLoop = useCallback(() => setLoop((l) => (l === "off" ? "all" : l === "all" ? "one" : "off")), [])
  const stop = useCallback(() => {
    audio.current!.pause()
    setQueue([])
    setIndex(0)
    setPlaying(false)
    setTime(0)
    setDuration(0)
  }, [])

  useEffect(() => {
    if (!track || !("mediaSession" in navigator)) return
    navigator.mediaSession.metadata = new MediaMetadata({
      title: track.title,
      artist: track.work,
      artwork: track.cover && !shouldBlur(track.age) ? [{ src: track.cover }] : [],
    })
    const h: [MediaSessionAction, MediaSessionActionHandler][] = [
      ["play", toggle],
      ["pause", toggle],
      ["previoustrack", prev],
      ["nexttrack", next],
      ["seekbackward", () => seekBy(-10)],
      ["seekforward", () => seekBy(10)],
    ]
    h.forEach(([k, fn]) => navigator.mediaSession.setActionHandler(k, fn))
  }, [track, toggle, prev, next, seekBy])

  useEffect(() => {
    if (!track) return
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement
      if (t.closest("input,textarea,select,button,a,[role=slider],[role=menuitem]") || e.metaKey || e.ctrlKey) return
      if (e.key === " ") (e.preventDefault(), toggle())
      else if (e.key === "ArrowRight") seekBy(10)
      else if (e.key === "ArrowLeft") seekBy(-10)
    }
    addEventListener("keydown", onKey)
    return () => removeEventListener("keydown", onKey)
  }, [track, toggle, seekBy])

  const value = useMemo<Player>(
    () => ({
      queue, index, track, playing, volume, rate, loop,
      play, toggle, next, prev, seek, seekBy, setVolume, setRate, cycleLoop, stop,
    }),
    [queue, index, track, playing, volume, rate, loop, play, toggle, next, prev, seek, seekBy, setVolume, setRate, cycleLoop, stop],
  )
  const timeValue = useMemo(() => ({ time, duration }), [time, duration])

  return (
    <PlayerCtx.Provider value={value}>
      <TimeCtx.Provider value={timeValue}>
        {children}
        <audio
          ref={audio}
          preload="metadata"
          onPlay={() => setPlaying(true)}
          onPause={() => setPlaying(false)}
          onTimeUpdate={(e) => {
            const a = e.currentTarget
            setTime(a.currentTime)
            if (track && Date.now() - lastSave.current > 5000) {
              lastSave.current = Date.now()
              localStorage.setItem(`player.pos:${track.src}`, String(a.currentTime))
            }
          }}
          onLoadedMetadata={(e) => {
            const a = e.currentTarget
            setDuration(a.duration)
            a.playbackRate = rate
            const p = resumeAt.current
            if (p > 5 && p < a.duration - 5) a.currentTime = p
          }}
          onEnded={() => {
            if (track) localStorage.removeItem(`player.pos:${track.src}`)
            if (loop === "all" || index < queue.length - 1) next()
          }}
          onError={() => track && toast.error(`再生できません: ${track.title}`)}
        />
      </TimeCtx.Provider>
    </PlayerCtx.Provider>
  )
}
