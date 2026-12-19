import { useEffect, useMemo, useState } from "react"
import { DownloadIcon, MinusIcon, PlusIcon } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { formatSize } from "@/lib/api"

const MAX_BYTES = 5 * 1024 * 1024
const SIZE_KEY = "textviewer.size"
const ENCODINGS = [
  { value: "auto", label: "自動判定" },
  { value: "utf-8", label: "UTF-8" },
  { value: "shift_jis", label: "Shift_JIS" },
  { value: "euc-jp", label: "EUC-JP" },
  { value: "utf-16le", label: "UTF-16" },
]

function decode(buf: ArrayBuffer, enc: string): { text: string; used: string } {
  const b = new Uint8Array(buf)
  if (enc !== "auto") return { text: new TextDecoder(enc).decode(b), used: enc }
  if (b[0] === 0xff && b[1] === 0xfe) return { text: new TextDecoder("utf-16le").decode(b), used: "utf-16le" }
  if (b[0] === 0xfe && b[1] === 0xff) return { text: new TextDecoder("utf-16be").decode(b), used: "utf-16be" }
  try {
    return { text: new TextDecoder("utf-8", { fatal: true }).decode(b), used: "utf-8" }
  } catch {
    return { text: new TextDecoder("shift_jis").decode(b), used: "shift_jis" }
  }
}

type Props = { src: string | null; name: string; size: number; onClose: () => void }

export function TextViewer({ src, name, size, onClose }: Props) {
  const [buf, setBuf] = useState<ArrayBuffer | null>(null)
  const [error, setError] = useState("")
  const [enc, setEnc] = useState("auto")
  const [fontSize, setFontSize] = useState(() => Number(localStorage.getItem(SIZE_KEY)) || 15)
  const tooBig = size > MAX_BYTES

  useEffect(() => {
    setBuf(null)
    setError("")
    setEnc("auto")
    if (!src || tooBig) return
    const ctl = new AbortController()
    fetch(src, { signal: ctl.signal })
      .then((r) => (r.ok ? r.arrayBuffer() : Promise.reject(new Error(`HTTP ${r.status}`))))
      .then(setBuf)
      .catch((e) => e.name !== "AbortError" && setError(e.message))
    return () => ctl.abort()
  }, [src, tooBig])

  const decoded = useMemo(() => {
    if (!buf) return null
    try {
      return decode(buf, enc)
    } catch (e) {
      return { text: "", used: String((e as Error).message) }
    }
  }, [buf, enc])

  const changeSize = (d: number) => {
    const n = Math.min(28, Math.max(11, fontSize + d))
    setFontSize(n)
    localStorage.setItem(SIZE_KEY, String(n))
  }
  const items = ENCODINGS.map((e) =>
    e.value === "auto" && decoded && enc === "auto" ? { ...e, label: `自動 (${decoded.used})` } : e,
  )

  return (
    <Dialog open={src != null} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="h-[92svh] grid-rows-[auto_minmax(0,1fr)] gap-2 px-3 pt-2 pb-3 sm:max-w-3xl">
        <DialogDescription className="sr-only">テキストビューア</DialogDescription>
        <div className="flex min-h-7 flex-wrap items-center gap-2 pr-8">
          <DialogTitle className="min-w-0 flex-1 truncate text-sm font-medium" title={name}>
            {name.split("/").pop()}
          </DialogTitle>
          <Select items={items} value={enc} onValueChange={(v) => v && setEnc(v)}>
            <SelectTrigger size="sm" aria-label="文字コード"><SelectValue /></SelectTrigger>
            <SelectContent>
              {items.map((e) => <SelectItem key={e.value} value={e.value}>{e.label}</SelectItem>)}
            </SelectContent>
          </Select>
          <div className="flex items-center">
            <Button variant="ghost" size="icon-sm" aria-label="文字を小さく" onClick={() => changeSize(-1)}><MinusIcon /></Button>
            <Button variant="ghost" size="icon-sm" aria-label="文字を大きく" onClick={() => changeSize(1)}><PlusIcon /></Button>
          </div>
        </div>
        <div className="min-h-0 overflow-auto rounded-lg bg-muted/40 p-3">
          {tooBig ? (
            <div className="grid place-items-center gap-3 py-10 text-sm text-muted-foreground">
              <p>ファイルが大きいため表示できません ({formatSize(size)})</p>
              {src && (
                <Button variant="outline" render={<a href={src} download />}>
                  <DownloadIcon /> ダウンロード
                </Button>
              )}
            </div>
          ) : error ? (
            <p className="py-10 text-center text-sm text-destructive">{error}</p>
          ) : !decoded ? (
            <p className="py-10 text-center text-sm text-muted-foreground">読み込み中...</p>
          ) : (
            <pre
              className="font-sans leading-relaxed break-words whitespace-pre-wrap"
              style={{ fontSize }}
            >
              {decoded.text}
            </pre>
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
