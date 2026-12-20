import { useMemo } from "react"
import { PlayIcon } from "lucide-react"
import { Link } from "react-router"
import { toast } from "sonner"
import { api, type Progress, type Work } from "@/lib/api"
import { basename, stripExt } from "@/lib/media"
import { usePlayer } from "@/lib/player"
import { isDone, queueFrom, resumePath } from "@/lib/queue"
import { BLUR_CLASS, useBlur } from "@/lib/settings"

/** Recently played works that haven't been finished, with one-tap resume. */
export function ContinueShelf({ works, recent }: { works: Work[]; recent: Progress[] }) {
  const items = useMemo(() => {
    const byId = new Map(works.map((w) => [w.id, w]))
    return recent
      .filter((p) => byId.has(p.work_id!) && !isDone(p) && byId.get(p.work_id!)!.status !== "finished")
      .slice(0, 10)
      .map((p) => ({ p, w: byId.get(p.work_id!)! }))
  }, [works, recent])
  if (!items.length) return null
  return (
    <section className="mb-6">
      <h2 className="mb-2 text-sm font-semibold">続きから</h2>
      <div className="-mx-3 -mt-1 flex gap-3 overflow-x-auto px-3 pt-1 pb-2 sm:-mx-1 sm:px-1">
        {items.map(({ p, w }) => <ContinueCard key={w.id} work={w} progress={p} />)}
      </div>
    </section>
  )
}

function ContinueCard({ work, progress }: { work: Work; progress: Progress }) {
  const blur = useBlur(work.age)
  const player = usePlayer()
  const ratio = progress.duration ? Math.min(1, progress.position / progress.duration) : 0

  async function resume() {
    try {
      const [detail, prog] = await Promise.all([api.get(work.id), api.progress(work.id)])
      const path = resumePath(detail, prog.last)
      if (!path) return void toast("続きのトラックが見つかりません")
      const q = queueFrom(detail, path, prog.tracks)
      player.play(q.tracks, q.index)
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  return (
    <div className="relative flex w-64 shrink-0 items-center gap-3 rounded-xl bg-card p-2 ring-1 ring-foreground/10">
      <Link to={`/works/${work.id}`} className="flex min-w-0 flex-1 items-center gap-3">
        <div className="size-14 shrink-0 overflow-hidden rounded bg-muted">
          {work.cover_url && (
            <img src={`/api/works/${work.id}/cover?w=160`} alt="" loading="lazy" className={`size-full object-cover ${blur ? BLUR_CLASS : ""}`} />
          )}
        </div>
        <div className="min-w-0 flex-1">
          <div className="truncate text-sm font-medium">{work.title}</div>
          <div className="truncate text-xs text-muted-foreground">{stripExt(basename(progress.path))}</div>
          <div className="mt-1.5 h-1 overflow-hidden rounded-full bg-muted">
            <div className="h-full bg-primary" style={{ width: `${ratio * 100}%` }} />
          </div>
        </div>
      </Link>
      <button
        type="button"
        onClick={resume}
        aria-label={`${work.title}を続きから再生`}
        className="grid size-9 shrink-0 place-items-center rounded-full bg-primary text-primary-foreground hover:opacity-90"
      >
        <PlayIcon className="size-4 fill-current" />
      </button>
    </div>
  )
}
