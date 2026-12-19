import { CheckCircle2Icon, CircleDashedIcon, Loader2Icon, XCircleIcon, XIcon } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Progress } from "@/components/ui/progress"

export type UploadItem = {
  id: string
  name: string
  status: "pending" | "uploading" | "processing" | "done" | "error"
  progress: number
  message?: string
}

export function UploadQueue({
  items,
  onDismiss,
  raised,
}: {
  items: UploadItem[]
  onDismiss: () => void
  raised?: boolean
}) {
  if (!items.length) return null
  const finished = items.every((i) => i.status === "done" || i.status === "error")
  return (
    <div className={`fixed right-4 z-40 ${raised ? "bottom-28 sm:bottom-24" : "bottom-4"} w-80 max-w-[calc(100vw-2rem)] rounded-xl bg-popover p-3 text-popover-foreground shadow-lg ring-1 ring-foreground/10`}>
      <div className="mb-2 flex items-center justify-between">
        <span className="text-sm font-medium">
          取り込み{items.length > 1 && ` (${items.filter((i) => i.status === "done" || i.status === "error").length}/${items.length})`}
        </span>
        {finished && (
          <Button variant="ghost" size="icon-xs" onClick={onDismiss} aria-label="閉じる">
            <XIcon />
          </Button>
        )}
      </div>
      <ul className="max-h-64 space-y-3 overflow-auto">
        {items.map((i) => (
          <li key={i.id} className="space-y-1">
            <div className="flex items-center gap-2 text-xs">
              {i.status === "done" && <CheckCircle2Icon className="size-4 shrink-0 text-green-500" />}
              {i.status === "error" && <XCircleIcon className="size-4 shrink-0 text-destructive" />}
              {i.status === "pending" && <CircleDashedIcon className="size-4 shrink-0 text-muted-foreground" />}
              {(i.status === "uploading" || i.status === "processing") && (
                <Loader2Icon className="size-4 shrink-0 animate-spin text-muted-foreground" />
              )}
              <span className="truncate">{i.name}</span>
            </div>
            {(i.status === "uploading" || (i.status === "processing" && i.progress > 0)) && (
              <Progress value={i.progress * 100} />
            )}
            {i.status === "pending" && <p className="text-xs text-muted-foreground">待機中</p>}
            {i.status === "processing" && i.progress === 0 && !i.message && (
              <p className="text-xs text-muted-foreground">展開・メタデータ取得中...</p>
            )}
            {i.message && (
              <p className={`text-xs ${i.status === "error" ? "text-destructive" : "text-muted-foreground"}`}>
                {i.message}
              </p>
            )}
          </li>
        ))}
      </ul>
    </div>
  )
}
