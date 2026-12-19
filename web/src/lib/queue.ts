import type { Progress, WorkDetail } from "@/lib/api"
import { basename, dirname, fileUrl, kindOf, naturalCompare, stripExt } from "@/lib/media"
import type { Track } from "@/lib/player"

export const audioPaths = (work: WorkDetail) =>
  work.files.filter((f) => kindOf(f.path) === "audio").map((f) => f.path).sort(naturalCompare)

export const audioIn = (work: WorkDetail, dir: string) => audioPaths(work).filter((p) => dirname(p) === dir)

export const isDone = (p: Progress) => p.duration != null && p.position >= p.duration - 5

export function trackOf(work: WorkDetail, path: string, progress: Progress[] = []): Track {
  const p = progress.find((x) => x.path === path)
  return {
    src: fileUrl(work.id, path),
    title: stripExt(basename(path)),
    work: work.title,
    cover: work.cover_url,
    age: work.age,
    workId: work.id,
    path,
    start: p && !isDone(p) ? p.position : 0,
  }
}

/** Queue for the folder of `path`, starting at it. */
export function queueFrom(work: WorkDetail, path: string, progress: Progress[] = []) {
  const list = audioIn(work, dirname(path))
  return { tracks: list.map((p) => trackOf(work, p, progress)), index: Math.max(0, list.indexOf(path)) }
}

/** Where "continue" should start: the last track, or the next one if it was finished. */
export function resumePath(work: WorkDetail, last: Progress | null): string | null {
  if (!last) return null
  const list = audioIn(work, dirname(last.path))
  const i = list.indexOf(last.path)
  if (i < 0) return null
  if (!isDone(last)) return last.path
  return list[i + 1] ?? null
}
