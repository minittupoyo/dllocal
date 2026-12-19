export type Kind = "audio" | "video" | "image" | "text" | "pdf" | "other"

const EXT: Record<Exclude<Kind, "other">, string[]> = {
  audio: ["mp3", "wav", "flac", "m4a", "aac", "ogg", "opus"],
  video: ["mp4", "webm", "m4v", "mov"],
  image: ["jpg", "jpeg", "png", "gif", "webp", "avif", "bmp"],
  pdf: ["pdf"],
  text: ["txt", "md", "log", "csv", "tsv", "json", "xml", "ini", "nfo", "srt", "vtt", "lrc"],
}

export function kindOf(path: string): Kind {
  const ext = path.split(".").pop()?.toLowerCase() ?? ""
  for (const k of Object.keys(EXT) as (keyof typeof EXT)[]) if (EXT[k].includes(ext)) return k
  return "other"
}

const collator = new Intl.Collator("ja", { numeric: true, sensitivity: "base" })
export const naturalCompare = (a: string, b: string) => collator.compare(a, b)

export const dirname = (p: string) => (p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : "")
export const basename = (p: string) => p.slice(p.lastIndexOf("/") + 1)
export const stripExt = (p: string) => p.replace(/\.[^.]+$/, "")

export const fileUrl = (workId: number, path: string) =>
  `/library/w${workId}/` + path.split("/").map(encodeURIComponent).join("/")

export function formatTime(s: number) {
  if (!isFinite(s) || s < 0) s = 0
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const sec = Math.floor(s % 60).toString().padStart(2, "0")
  return h ? `${h}:${m.toString().padStart(2, "0")}:${sec}` : `${m}:${sec}`
}
