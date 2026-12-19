import { useState } from "react"
import { CheckIcon, PlusIcon } from "lucide-react"
import { toast } from "sonner"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { api } from "@/lib/api"
import { useLibrary } from "@/lib/library"

export function CollectionDialog({
  open,
  workId,
  memberOf,
  onClose,
  onChange,
}: {
  open: boolean
  workId: number
  memberOf: number[]
  onClose: () => void
  onChange: (ids: number[]) => void
}) {
  const { collections, reloadCollections } = useLibrary()
  const [name, setName] = useState("")
  const [busy, setBusy] = useState(false)

  async function run(fn: () => Promise<number[]>) {
    setBusy(true)
    try {
      onChange(await fn())
      await reloadCollections()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const toggle = (id: number) =>
    run(async () => {
      if (memberOf.includes(id)) {
        await api.removeFromCollection(id, workId)
        return memberOf.filter((x) => x !== id)
      }
      await api.addToCollection(id, workId)
      return [...memberOf, id]
    })

  const create = () =>
    run(async () => {
      const c = await api.createCollection(name.trim())
      await api.addToCollection(c.id, workId)
      setName("")
      return [...memberOf, c.id]
    })

  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>コレクションに追加</DialogTitle>
          <DialogDescription>チェックした作品はコレクションで絞り込めます。</DialogDescription>
        </DialogHeader>
        {collections.length > 0 && (
          <ul className="-mx-2 max-h-72 overflow-y-auto">
            {collections.map((c) => {
              const on = memberOf.includes(c.id)
              return (
                <li key={c.id}>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => toggle(c.id)}
                    aria-pressed={on}
                    className="flex w-full items-center gap-3 rounded-lg px-2 py-2 text-left text-sm hover:bg-muted disabled:opacity-60"
                  >
                    <span
                      className={`grid size-5 shrink-0 place-items-center rounded border ${on ? "border-primary bg-primary text-primary-foreground" : ""}`}
                    >
                      {on && <CheckIcon className="size-3.5" />}
                    </span>
                    <span className="flex-1 truncate">{c.name}</span>
                    <span className="text-xs text-muted-foreground">{c.count}</span>
                  </button>
                </li>
              )
            })}
          </ul>
        )}
        <form
          className="flex gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            if (name.trim()) create()
          }}
        >
          <Input value={name} onChange={(e) => setName(e.target.value)} placeholder="新しいコレクション名" aria-label="新しいコレクション名" />
          <Button type="submit" disabled={!name.trim() || busy}>
            <PlusIcon /> 作成
          </Button>
        </form>
      </DialogContent>
    </Dialog>
  )
}
