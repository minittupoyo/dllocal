import { useState } from "react"
import { BookOpenIcon, LogOutIcon, SettingsIcon } from "lucide-react"
import { Link } from "react-router"
import { ThemeToggle } from "@/components/theme-toggle"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Label } from "@/components/ui/label"
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select"
import { useAuth } from "@/lib/auth"
import { useSettings, type BlurLevel, type HideLevel } from "@/lib/settings"

const BLUR = [
  { value: "off", label: "ぼかさない" },
  { value: "r18", label: "R-18をぼかす" },
  { value: "r15", label: "R-15とR-18をぼかす" },
]

const HIDE = [
  { value: "off", label: "非表示にしない" },
  { value: "r18", label: "R-18" },
  { value: "r18r15", label: "R-18/R-15" },
]

export function HeaderActions() {
  const [open, setOpen] = useState(false)
  const { blur, setBlur, hide, setHide } = useSettings()
  const { required, logout } = useAuth()
  return (
    <>
      <ThemeToggle />
      <Button variant="ghost" size="icon" aria-label="設定" onClick={() => setOpen(true)}>
        <SettingsIcon />
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>設定</DialogTitle>
            <DialogDescription>この端末のブラウザに保存されます。</DialogDescription>
          </DialogHeader>
          <div className="space-y-1.5">
            <Label>サムネイルのぼかし</Label>
            <Select items={BLUR} value={blur} onValueChange={(v) => v && setBlur(v as BlurLevel)}>
              <SelectTrigger className="w-full"><SelectValue /></SelectTrigger>
              <SelectContent>
                {BLUR.map((b) => <SelectItem key={b.value} value={b.value}>{b.label}</SelectItem>)}
              </SelectContent>
            </Select>
            <p className="text-xs text-muted-foreground">
              一覧、詳細ページ、プレイヤーの表紙に適用されます。詳細ページの表紙はタップで一時的に表示できます。
            </p>
          </div>
          <div className="space-y-1.5">
            <Label>非表示にするコンテンツ</Label>
            <Select items={HIDE} value={hide} onValueChange={(v) => v && setHide(v as HideLevel)}>
              <SelectTrigger className="w-full"><SelectValue /></SelectTrigger>
              <SelectContent>
                {HIDE.map((b) => <SelectItem key={b.value} value={b.value}>{b.label}</SelectItem>)}
              </SelectContent>
            </Select>
            <p className="text-xs text-muted-foreground">
              選択した年齢区分の作品をライブラリ一覧と「続きから」に表示しません。
            </p>
          </div>
          <Button variant="outline" render={<Link to="/docs" onClick={() => setOpen(false)} />}>
            <BookOpenIcon /> APIドキュメント
          </Button>
          {required && (
            <Button variant="outline" onClick={logout}>
              <LogOutIcon /> ログアウト
            </Button>
          )}
        </DialogContent>
      </Dialog>
    </>
  )
}
