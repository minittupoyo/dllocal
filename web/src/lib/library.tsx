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
import { UploadIcon } from "lucide-react"
import { toast } from "sonner"
import { UploadQueue, type UploadItem } from "@/components/upload-queue"
import { api, uploadFile, type Collection, type Progress, type ScanStatus, type Work, type WorkState } from "@/lib/api"
import { usePlayer } from "@/lib/player"

type Library = {
  works: Work[] | null
  reload: () => Promise<void>
  collections: Collection[]
  reloadCollections: () => Promise<void>
  recent: Progress[]
  reloadRecent: () => Promise<void>
  setWorkState: (id: number, state: WorkState) => Promise<Work | undefined>
  pickFiles: () => void
  scan: () => Promise<void>
}

const Ctx = createContext<Library | null>(null)
export const useLibrary = () => useContext(Ctx)!

export function LibraryProvider({ children }: { children: ReactNode }) {
  const [works, setWorks] = useState<Work[] | null>(null)
  const [uploads, setUploads] = useState<UploadItem[]>([])
  const [dragging, setDragging] = useState(false)
  const [scanning, setScanning] = useState(false)
  const lastDone = useRef(0)
  const fileInput = useRef<HTMLInputElement>(null)
  const hasPlayer = !!usePlayer().track

  const reload = useCallback(
    () => api.list().then(setWorks).catch((e) => void toast.error(e.message)),
    [],
  )
  useEffect(() => void reload(), [reload])

  const [collections, setCollections] = useState<Collection[]>([])
  const reloadCollections = useCallback(
    () => api.collections().then(setCollections).catch((e) => void toast.error(e.message)),
    [],
  )
  useEffect(() => void reloadCollections(), [reloadCollections])

  const [recent, setRecent] = useState<Progress[]>([])
  const reloadRecent = useCallback(() => api.recent(100).then(setRecent).catch(() => {}), [])
  useEffect(() => void reloadRecent(), [reloadRecent])

  const setWorkState = useCallback(async (id: number, state: WorkState) => {
    try {
      const w = await api.setState(id, state)
      setWorks((ws) => ws && ws.map((x) => (x.id === id ? w : x)))
      return w
    } catch (e) {
      toast.error((e as Error).message)
    }
  }, [])

  const patchUpload = (id: string, p: Partial<UploadItem>) =>
    setUploads((u) => u.map((i) => (i.id === id ? { ...i, ...p } : i)))

  const upload = useCallback(
    async (list: FileList | File[]) => {
      const all = [...list]
      const volumes = all.filter((f) => /\.part0*(?:[2-9]|\d{2,})\.rar$|\.r\d{2}$/i.test(f.name))
      if (volumes.length) toast.warning("分割アーカイブの続きは取り込めません。分割ファイルは data/inbox/ に置いて取り込んでください")
      const files = all.filter((f) => /\.(zip|rar|exe)$/i.test(f.name) && !volumes.includes(f))
      if (!files.length) {
        if (!volumes.length) toast.error("zip/rar/exeファイルを選択してください")
        return
      }
      const items = files.map((f, n) => ({
        id: `${Date.now()}-${n}`,
        name: f.name,
        status: "uploading" as const,
        progress: 0,
      }))
      setUploads((u) => [...u.filter((i) => i.status === "uploading" || i.status === "processing"), ...items])
      for (const [n, f] of files.entries()) {
        const id = items[n].id
        try {
          const r = await uploadFile(
            f,
            (p) => patchUpload(id, { progress: p }),
            () => patchUpload(id, { status: "processing" }),
          )
          if (r.error) patchUpload(id, { status: "error", message: r.error })
          else
            patchUpload(id, {
              status: "done",
              message: r.work?.meta_fetched ? r.work.title : "メタデータ未取得(作品IDを設定してください)",
            })
        } catch (e) {
          patchUpload(id, { status: "error", message: (e as Error).message })
        }
        await reload()
      }
    },
    [reload],
  )

  useEffect(() => {
    let depth = 0
    const hasFiles = (e: DragEvent) => e.dataTransfer?.types.includes("Files")
    const enter = (e: DragEvent) => hasFiles(e) && (e.preventDefault(), depth++, setDragging(true))
    const leave = (e: DragEvent) => hasFiles(e) && --depth <= 0 && ((depth = 0), setDragging(false))
    const over = (e: DragEvent) => hasFiles(e) && e.preventDefault()
    const drop = (e: DragEvent) => {
      if (!hasFiles(e)) return
      e.preventDefault()
      depth = 0
      setDragging(false)
      upload(e.dataTransfer!.files)
    }
    addEventListener("dragenter", enter)
    addEventListener("dragleave", leave)
    addEventListener("dragover", over)
    addEventListener("drop", drop)
    return () => {
      removeEventListener("dragenter", enter)
      removeEventListener("dragleave", leave)
      removeEventListener("dragover", over)
      removeEventListener("drop", drop)
    }
  }, [upload])

  const applyScan = useCallback(
    (s: ScanStatus) => {
      setUploads((u) => [
        ...u.filter((i) => !i.id.startsWith("scan:")),
        ...s.items.map((it) => ({
          id: `scan:${it.name}`,
          name: it.name,
          status: it.status,
          progress: it.progress,
          message: it.message,
        })),
      ])
      const finished = s.items.filter((i) => i.status === "done" || i.status === "error").length
      if (finished !== lastDone.current) {
        lastDone.current = finished
        reload()
      }
      return s.running
    },
    [reload],
  )

  const scan = useCallback(async () => {
    try {
      const s = await api.scan()
      if (!s.items.length) return void toast("inbox にアーカイブがありません")
      lastDone.current = 0
      if (applyScan(s)) setScanning(true)
    } catch (e) {
      toast.error((e as Error).message)
    }
  }, [applyScan])

  useEffect(() => {
    api.scanStatus().then((s) => s.running && applyScan(s) && setScanning(true)).catch(() => {})
  }, [applyScan])

  useEffect(() => {
    if (!scanning) return
    const t = setInterval(async () => {
      try {
        const s = await api.scanStatus()
        if (!applyScan(s)) {
          setScanning(false)
          const ok = s.items.filter((i) => i.status === "done").length
          const ng = s.items.filter((i) => i.status === "error").length
          toast[ng ? "warning" : "success"](`inbox取り込み完了: ${ok}件成功${ng ? `、${ng}件失敗` : ""}`)
        }
      } catch {
        setScanning(false)
      }
    }, 1000)
    return () => clearInterval(t)
  }, [scanning, applyScan])

  const value = useMemo(
    () => ({
      works, reload, collections, reloadCollections, recent, reloadRecent, setWorkState, scan,
      pickFiles: () => fileInput.current?.click(),
    }),
    [works, reload, collections, reloadCollections, recent, reloadRecent, setWorkState, scan],
  )

  return (
    <Ctx.Provider value={value}>
      {children}
      <input
        ref={fileInput}
        type="file"
        accept=".zip,.rar,.exe"
        multiple
        hidden
        onChange={(e) => {
          if (e.target.files) upload(e.target.files)
          e.target.value = ""
        }}
      />
      <UploadQueue items={uploads} onDismiss={() => setUploads([])} raised={hasPlayer} />
      {dragging && (
        <div className="pointer-events-none fixed inset-0 z-50 grid place-items-center bg-background/80 backdrop-blur-sm">
          <div className="flex flex-col items-center gap-3 rounded-2xl border-2 border-dashed border-primary p-16 text-lg font-medium">
            <UploadIcon className="size-10" />
            ここにzip/rar/exeをドロップ
          </div>
        </div>
      )}
    </Ctx.Provider>
  )
}
