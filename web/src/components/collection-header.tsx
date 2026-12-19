import { useState } from "react"
import { PencilIcon, Trash2Icon } from "lucide-react"
import { toast } from "sonner"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { api, type Collection } from "@/lib/api"
import { useLibrary } from "@/lib/library"

/** Title of the selected collection with rename/delete. */
export function CollectionHeader({ collection, onDeleted }: { collection: Collection; onDeleted: () => void }) {
  const { reloadCollections } = useLibrary()
  const [renaming, setRenaming] = useState(false)
  const [deleting, setDeleting] = useState(false)

  async function remove() {
    try {
      await api.deleteCollection(collection.id)
      onDeleted()
      await reloadCollections()
      toast.success("コレクションを削除しました")
    } catch (e) {
      toast.error((e as Error).message)
    }
  }

  return (
    <div className="mb-4 flex items-center gap-2">
      <h2 className="text-base font-semibold">{collection.name}</h2>
      <Button variant="ghost" size="icon-sm" aria-label="コレクション名を変更" onClick={() => setRenaming(true)}>
        <PencilIcon />
      </Button>
      <Button variant="ghost" size="icon-sm" aria-label="コレクションを削除" onClick={() => setDeleting(true)}>
        <Trash2Icon />
      </Button>

      <RenameDialog
        key={`${collection.id}-${renaming}`}
        open={renaming}
        collection={collection}
        onClose={() => setRenaming(false)}
        onSaved={reloadCollections}
      />
      <AlertDialog open={deleting} onOpenChange={setDeleting}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>コレクション「{collection.name}」を削除しますか？</AlertDialogTitle>
            <AlertDialogDescription>コレクション内の作品は削除されません。</AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>キャンセル</AlertDialogCancel>
            <AlertDialogAction variant="destructive" onClick={remove}>
              削除
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}

function RenameDialog({
  open,
  collection,
  onClose,
  onSaved,
}: {
  open: boolean
  collection: Collection
  onClose: () => void
  onSaved: () => Promise<void>
}) {
  const [name, setName] = useState(collection.name)
  const [busy, setBusy] = useState(false)

  async function save() {
    setBusy(true)
    try {
      await api.renameCollection(collection.id, name.trim())
      await onSaved()
      onClose()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>コレクション名を変更</DialogTitle>
        </DialogHeader>
        <form
          id="rename-collection"
          className="space-y-1.5"
          onSubmit={(e) => {
            e.preventDefault()
            if (name.trim()) save()
          }}
        >
          <Label htmlFor="collection-name">名前</Label>
          <Input id="collection-name" value={name} autoFocus onChange={(e) => setName(e.target.value)} />
        </form>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>キャンセル</Button>
          <Button type="submit" form="rename-collection" disabled={!name.trim() || name.trim() === collection.name || busy}>
            保存
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
