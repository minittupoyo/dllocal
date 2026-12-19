export type Work = {
  id: number
  product_id: string | null
  title: string
  maker: string | null
  work_type: string | null
  age: string | null
  genres: string[]
  creators: Record<string, string[]>
  release_date: string | null
  description: string | null
  cover_url: string | null
  source_file: string | null
  size: number
  meta_fetched: number
  added_at: string
  favorite: boolean
  rating: number
  status: WorkStatus | null
  updated_at: string
}

export type TrackInfo = {
  path: string
  dir: string
  name: string
  size: number
  mime: string
  url: string
  duration: number | null
  subtitle: { path: string; url: string } | null
}

export type WorkStatus = "listening" | "finished" | "on_hold"
export type WorkState = { favorite?: boolean; rating?: number; status?: WorkStatus | "" }
export type Progress = { work_id?: number; path: string; position: number; duration: number | null; updated_at: string }
export type WorkProgress = { last: Progress | null; tracks: Progress[] }
export type Collection = {
  id: number
  name: string
  count: number
  cover_url: string | null
  created_at: string
  updated_at: string
  works?: Work[]
}

export type WorkDetail = Work & { files: { path: string; size: number }[]; collection_ids: number[] }
export type ScanItem = {
  name: string
  status: "pending" | "processing" | "done" | "error"
  progress: number
  message?: string
}
export type ScanStatus = { running: boolean; items: ScanItem[] }
export type ImportResult = { name: string; work?: Work; error?: string }

export const UNAUTHORIZED = "auth:unauthorized"

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, init)
  const body = await res.json().catch(() => ({}))
  if (res.status === 401 && !url.startsWith("/api/login")) dispatchEvent(new Event(UNAUTHORIZED))
  if (!res.ok) throw new Error(body.detail || `HTTP ${res.status} ${res.statusText}`)
  return body as T
}

const json = (method: string, body: unknown): RequestInit => ({
  method,
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
})

export const api = {
  session: () => request<{ auth_required: boolean; authenticated: boolean }>("/api/session"),
  login: (password: string) => request<{ ok: boolean }>("/api/login", json("POST", { password })),
  logout: () => request<{ ok: boolean }>("/api/logout", { method: "POST" }),
  list: () => request<Work[]>("/api/works"),
  get: (id: number) => request<WorkDetail>(`/api/works/${id}`),
  patch: (id: number, body: Partial<Pick<Work, "title" | "maker" | "product_id">>) =>
    request<Work>(`/api/works/${id}`, json("PATCH", body)),
  refresh: (id: number) => request<Work>(`/api/works/${id}/refresh`, { method: "POST" }),
  remove: (id: number) => request<{ ok: boolean }>(`/api/works/${id}`, { method: "DELETE" }),
  setState: (id: number, body: WorkState) => request<Work>(`/api/works/${id}/state`, json("PUT", body)),
  tracks: (id: number) => request<TrackInfo[]>(`/api/works/${id}/tracks`),
  progress: (id: number) => request<WorkProgress>(`/api/works/${id}/progress`),
  saveProgress: (
    id: number,
    body: { path: string; position: number; duration?: number; updated_at?: string },
    keepalive = false,
  ) =>
    request<Progress>(`/api/works/${id}/progress`, { ...json("PUT", body), keepalive }),
  recent: (limit = 20) => request<Progress[]>(`/api/progress?limit=${limit}`),
  collections: () => request<Collection[]>("/api/collections"),
  collection: (id: number) => request<Collection>(`/api/collections/${id}`),
  createCollection: (name: string) => request<Collection>("/api/collections", json("POST", { name })),
  renameCollection: (id: number, name: string) => request<Collection>(`/api/collections/${id}`, json("PATCH", { name })),
  deleteCollection: (id: number) => request<{ ok: boolean }>(`/api/collections/${id}`, { method: "DELETE" }),
  addToCollection: (id: number, workId: number) =>
    request<Collection>(`/api/collections/${id}/works`, json("POST", { work_id: workId })),
  removeFromCollection: (id: number, workId: number) =>
    request<Collection>(`/api/collections/${id}/works/${workId}`, { method: "DELETE" }),
  scan: () => request<ScanStatus>("/api/scan", { method: "POST" }),
  scanStatus: () => request<ScanStatus>("/api/scan"),
}

export function uploadFile(
  file: File,
  onProgress: (ratio: number) => void,
  onSent: () => void,
): Promise<ImportResult> {
  return new Promise((resolve, reject) => {
    const fd = new FormData()
    fd.append("files", file)
    const xhr = new XMLHttpRequest()
    xhr.upload.onprogress = (e) => e.lengthComputable && onProgress(e.loaded / e.total)
    xhr.upload.onload = onSent
    xhr.onload = () => {
      let body: any = null
      try {
        body = JSON.parse(xhr.responseText)
      } catch {
        // non-JSON response
      }
      if (xhr.status === 401) dispatchEvent(new Event(UNAUTHORIZED))
      if (xhr.status >= 300 || !body) {
        reject(new Error(body?.detail || `HTTP ${xhr.status} ${xhr.statusText}`))
      } else {
        resolve(body[0])
      }
    }
    xhr.onerror = () => reject(new Error("ネットワークエラー"))
    xhr.open("POST", "/api/upload")
    xhr.send(fd)
  })
}

export function formatSize(n: number) {
  if (n >= 1e9) return `${(n / 1e9).toFixed(2)} GB`
  if (n >= 1e6) return `${(n / 1e6).toFixed(1)} MB`
  if (n >= 1e3) return `${Math.round(n / 1e3)} KB`
  return `${n} B`
}

export const dlsiteUrl = (pid: string) =>
  `https://www.dlsite.com/maniax/work/=/product_id/${pid}.html`
