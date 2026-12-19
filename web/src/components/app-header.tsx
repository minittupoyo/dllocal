import type { ReactNode } from "react"
import { FolderInputIcon, LibraryBigIcon, UploadIcon } from "lucide-react"
import { Link } from "react-router"
import { HeaderActions } from "@/components/header-actions"
import { Button } from "@/components/ui/button"
import { useLibrary } from "@/lib/library"
import { libraryHref } from "@/lib/nav"

/** Shared header: logo, page-specific controls (children) and global actions. */
export function AppHeader({ children, stickyOnMobile = false }: { children?: ReactNode; stickyOnMobile?: boolean }) {
  const { scan, pickFiles } = useLibrary()
  return (
    <header className={`top-0 z-30 border-b bg-background/80 backdrop-blur ${stickyOnMobile ? "sticky" : "sm:sticky"}`}>
      <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-2 px-3 py-2.5 sm:px-4 sm:py-3">
        <Link to={libraryHref()} className="mr-2 flex items-center gap-2 font-semibold max-sm:order-1">
          <LibraryBigIcon className="size-5" />
          DLlocal
        </Link>
        {children}
        <div className="ml-auto flex items-center gap-1 sm:gap-2 max-sm:order-2">
          <Button variant="outline" onClick={scan} title="data/inbox 内のアーカイブを取り込む">
            <FolderInputIcon />
            <span className="hidden sm:inline">inbox取込</span>
          </Button>
          <Button onClick={pickFiles}>
            <UploadIcon />
            <span className="hidden sm:inline">アーカイブを追加</span>
          </Button>
          <HeaderActions />
        </div>
      </div>
    </header>
  )
}
