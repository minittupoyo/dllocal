import { HeartIcon, ImageOffIcon } from "lucide-react"
import { Link } from "react-router"
import { Badge } from "@/components/ui/badge"
import type { Work } from "@/lib/api"
import { BLUR_CLASS, useBlur } from "@/lib/settings"

export function WorkCard({ work }: { work: Work }) {
  const blur = useBlur(work.age)
  return (
    <Link
      to={`/works/${work.id}`}
      className="group flex flex-col overflow-hidden rounded-xl bg-card text-left ring-1 ring-foreground/10 transition hover:-translate-y-0.5 hover:ring-foreground/30 focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
    >
      <div className="relative aspect-[4/3] overflow-hidden bg-muted">
        {work.cover_url ? (
          <img src={`/api/works/${work.id}/cover?w=320`} alt="" loading="lazy" className={`size-full object-cover ${blur ? BLUR_CLASS : ""}`} />
        ) : (
          <div className="grid size-full place-items-center text-muted-foreground">
            <ImageOffIcon className="size-6" />
          </div>
        )}
        {work.favorite && (
          <HeartIcon aria-label="お気に入り" className="absolute top-2 right-2 size-5 fill-rose-500 text-white drop-shadow" />
        )}
        {work.age && work.age !== "全年齢" && (
          <Badge variant="destructive" className="absolute top-2 left-2">
            {work.age}
          </Badge>
        )}
      </div>
      <div className="flex flex-1 flex-col gap-1 p-3">
        <div className="line-clamp-2 text-sm leading-snug font-medium">{work.title}</div>
        <div className="truncate text-xs text-muted-foreground">{work.maker ?? "メタデータなし"}</div>
        <div className="mt-auto flex items-center gap-1.5 pt-1 text-xs text-muted-foreground">
          {work.product_id && <span className="font-mono">{work.product_id}</span>}
          {work.work_type && <Badge variant="secondary">{work.work_type}</Badge>}
        </div>
      </div>
    </Link>
  )
}

export function WorkCardSkeleton() {
  return (
    <div className="overflow-hidden rounded-xl ring-1 ring-foreground/10">
      <div className="aspect-[4/3] animate-pulse bg-muted" />
      <div className="space-y-2 p-3">
        <div className="h-4 w-4/5 animate-pulse rounded bg-muted" />
        <div className="h-3 w-1/2 animate-pulse rounded bg-muted" />
      </div>
    </div>
  )
}
