import { Fragment, useEffect, useMemo, useState, type ReactNode } from "react"
import { ChevronLeftIcon, DownloadIcon, LockOpenIcon } from "lucide-react"
import { Link } from "react-router"
import { AppHeader } from "@/components/app-header"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { libraryHref } from "@/lib/nav"
import {
  METHODS,
  opAnchor,
  refName,
  resolve,
  schemaAnchor,
  type Operation,
  type Schema,
  type Spec,
} from "@/lib/openapi"

const METHOD_CLASS: Record<string, string> = {
  get: "bg-sky-500/15 text-sky-700 dark:text-sky-300",
  post: "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300",
  put: "bg-amber-500/15 text-amber-700 dark:text-amber-300",
  patch: "bg-violet-500/15 text-violet-700 dark:text-violet-300",
  delete: "bg-rose-500/15 text-rose-700 dark:text-rose-300",
}

type Entry = { method: string; path: string; op: Operation }

export default function DocsPage() {
  const [spec, setSpec] = useState<Spec | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    fetch("/api/openapi.json")
      .then((r) => (r.ok ? r.json() : Promise.reject(new Error(`HTTP ${r.status}`))))
      .then(setSpec)
      .catch((e) => setError(e.message))
  }, [])

  useEffect(() => {
    if (spec && location.hash) document.getElementById(decodeURIComponent(location.hash.slice(1)))?.scrollIntoView()
  }, [spec])

  const groups = useMemo(() => {
    if (!spec) return []
    const entries: Entry[] = Object.entries(spec.paths).flatMap(([path, ops]) =>
      METHODS.filter((m) => ops[m]).map((m) => ({ method: m, path, op: ops[m] })),
    )
    return spec.tags.map((t) => ({ ...t, entries: entries.filter((e) => e.op.tags[0] === t.name) }))
  }, [spec])

  return (
    <>
      <AppHeader>
        <Button variant="ghost" className="-ml-1 max-sm:order-first max-sm:-mr-1" aria-label="戻る" render={<Link to={libraryHref()} />}>
          <ChevronLeftIcon />
          <span className="max-sm:hidden">戻る</span>
        </Button>
      </AppHeader>
      <main className="mx-auto max-w-7xl px-3 py-4 sm:px-4 sm:py-6">
        {error ? (
          <p className="py-20 text-center text-muted-foreground">API仕様を読み込めませんでした({error})</p>
        ) : !spec ? (
          <div className="h-56 animate-pulse rounded-xl bg-muted" />
        ) : (
          <div className="lg:grid lg:grid-cols-[14rem_minmax(0,1fr)] lg:gap-8">
            <nav className="sticky top-20 hidden max-h-[calc(100svh-6rem)] overflow-y-auto pr-2 text-sm lg:block" aria-label="目次">
              {groups.map((g) => (
                <div key={g.name} className="mb-4">
                  <a href={`#tag-${g.name}`} className="mb-1 block font-semibold hover:underline">{g.name}</a>
                  <ul className="space-y-0.5">
                    {g.entries.map((e) => (
                      <li key={e.method + e.path}>
                        <a href={`#${opAnchor(e.method, e.path)}`} className="block truncate text-muted-foreground hover:text-foreground">
                          {e.op.summary}
                        </a>
                      </li>
                    ))}
                  </ul>
                </div>
              ))}
              <a href="#schemas" className="block font-semibold hover:underline">スキーマ</a>
            </nav>

            <div className="min-w-0 space-y-10">
              <section className="space-y-3">
                <div className="flex flex-wrap items-center gap-3">
                  <h1 className="text-xl font-semibold">{spec.info.title}</h1>
                  <Badge variant="secondary">v{spec.info.version}</Badge>
                  <Button variant="outline" size="sm" className="ml-auto" render={<a href="/api/openapi.json" download="dllocal-openapi.json" />}>
                    <DownloadIcon /> OpenAPI JSON
                  </Button>
                </div>
                {spec.info.description && <Markdown text={spec.info.description} />}
              </section>

              {groups.map((g) => (
                <section key={g.name} id={`tag-${g.name}`} className="scroll-mt-20 space-y-4">
                  <div>
                    <h2 className="text-lg font-semibold">{g.name}</h2>
                    {g.description && <p className="text-sm text-muted-foreground">{g.description}</p>}
                  </div>
                  {g.entries.map((e) => <OperationCard key={e.method + e.path} spec={spec} entry={e} />)}
                </section>
              ))}

              <section id="schemas" className="scroll-mt-20 space-y-4">
                <h2 className="text-lg font-semibold">スキーマ</h2>
                {Object.entries(spec.components.schemas).map(([name, s]) => (
                  <div key={name} id={schemaAnchor(name)} className="scroll-mt-20 rounded-xl bg-card p-4 ring-1 ring-foreground/10">
                    <h3 className="mb-2 font-mono text-sm font-semibold">{name}</h3>
                    <SchemaView schema={s} />
                  </div>
                ))}
              </section>
            </div>
          </div>
        )}
      </main>
    </>
  )
}

function OperationCard({ spec, entry: { method, path, op } }: { spec: Spec; entry: Entry }) {
  const params = (op.parameters ?? []).map((p) => resolve(spec, p))
  const body = op.requestBody && Object.entries(op.requestBody.content)[0]
  return (
    <article id={opAnchor(method, path)} className="scroll-mt-20 space-y-3 rounded-xl bg-card p-4 ring-1 ring-foreground/10">
      <div className="flex flex-wrap items-center gap-2">
        <span className={`rounded px-1.5 py-0.5 font-mono text-xs font-bold uppercase ${METHOD_CLASS[method]}`}>{method}</span>
        <code className="font-mono text-sm break-all">{path}</code>
        {op.security?.length === 0 && (
          <Badge variant="outline" className="ml-auto">
            <LockOpenIcon /> 認証不要
          </Badge>
        )}
      </div>
      <h3 className="font-medium">{op.summary}</h3>
      {op.description && <Markdown text={op.description} />}

      {params.length > 0 && (
        <Block title="パラメータ">
          <Table
            head={["名前", "場所", "型", "説明"]}
            rows={params.map((p) => [
              <Name key="n" name={p.name} required={p.required} />,
              <span key="i" className="text-muted-foreground">{p.in === "path" ? "パス" : p.in === "query" ? "クエリ" : p.in}</span>,
              <TypeLabel key="t" schema={p.schema} />,
              <Desc key="d" text={p.description} schema={p.schema} />,
            ])}
          />
        </Block>
      )}

      {body && (
        <Block title={`リクエストボディ (${body[0]})`}>
          <SchemaView schema={body[1].schema} />
        </Block>
      )}

      <Block title="レスポンス">
        <div className="space-y-3">
          {Object.entries(op.responses).map(([code, r0]) => {
            const r = resolve(spec, r0)
            const content = r.content && Object.entries(r.content)[0]
            return (
              <div key={code} className="space-y-1.5">
                <div className="flex flex-wrap items-baseline gap-2 text-sm">
                  <span className={`font-mono font-semibold ${code.startsWith("2") ? "text-emerald-600 dark:text-emerald-400" : "text-rose-600 dark:text-rose-400"}`}>
                    {code}
                  </span>
                  <span>{r.description}</span>
                  {content && content[0] !== "application/json" && <span className="font-mono text-xs text-muted-foreground">{content[0]}</span>}
                </div>
                {r.headers &&
                  Object.entries(r.headers).map(([h, v]) => (
                    <p key={h} className="text-xs text-muted-foreground">
                      ヘッダ <code className="font-mono text-foreground">{h}</code>: {v.description}
                    </p>
                  ))}
                {content && content[0] === "application/json" && code.startsWith("2") && <SchemaView schema={content[1].schema} />}
              </div>
            )
          })}
        </div>
      </Block>
    </article>
  )
}

function Block({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="space-y-1.5">
      <h4 className="text-xs font-semibold text-muted-foreground">{title}</h4>
      {children}
    </div>
  )
}

function Table({ head, rows }: { head: string[]; rows: ReactNode[][] }) {
  return (
    <div className="overflow-x-auto rounded-lg border">
      <table className="w-full text-sm">
        <thead className="bg-muted/50 text-left text-xs text-muted-foreground">
          <tr>{head.map((h) => <th key={h} className="px-3 py-1.5 font-medium whitespace-nowrap">{h}</th>)}</tr>
        </thead>
        <tbody className="divide-y">
          {rows.map((r, i) => (
            <tr key={i} className="align-top">
              {r.map((c, j) => <td key={j} className={`px-3 py-1.5 ${j < r.length - 1 ? "whitespace-nowrap" : "min-w-56"}`}>{c}</td>)}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

const Name = ({ name, required }: { name: string; required?: boolean }) => (
  <span className="font-mono">
    {name}
    {required && <span className="ml-0.5 text-rose-500" title="必須">*</span>}
  </span>
)

function Desc({ text, schema }: { text?: string; schema: Schema }) {
  const extras: ReactNode[] = []
  const values = schema.enum ?? schema.items?.enum
  if (values) extras.push(<>値: {values.map((v, i) => <Fragment key={i}>{i > 0 && " / "}<code className="font-mono">{JSON.stringify(v)}</code></Fragment>)}</>)
  if (schema.minimum != null || schema.maximum != null) extras.push(`範囲: ${schema.minimum ?? ""}〜${schema.maximum ?? ""}`)
  if (schema.default !== undefined) extras.push(<>既定値: <code className="font-mono">{JSON.stringify(schema.default)}</code></>)
  if (schema.examples?.length) extras.push(<>例: <code className="font-mono">{schema.examples.map((e) => JSON.stringify(e)).join(", ")}</code></>)
  return (
    <div className="space-y-0.5">
      {text && <Inline text={text} />}
      {extras.map((e, i) => <div key={i} className="text-xs text-muted-foreground">{e}</div>)}
    </div>
  )
}

function TypeLabel({ schema }: { schema: Schema }): ReactNode {
  if (schema.$ref) {
    const n = refName(schema.$ref)
    return <a href={`#${schemaAnchor(n)}`} className="font-mono text-primary hover:underline">{n}</a>
  }
  if (schema.oneOf) return <Join items={schema.oneOf.map((s, i) => <TypeLabel key={i} schema={s} />)} />
  if (schema.allOf) return <Join items={schema.allOf.map((s, i) => <TypeLabel key={i} schema={s} />)} sep=" & " />
  const types = Array.isArray(schema.type) ? schema.type : [schema.type ?? "any"]
  return (
    <Join
      items={types.map((t, i) =>
        t === "array" && schema.items ? (
          <span key={i} className="font-mono">
            <TypeLabel schema={schema.items} />[]
          </span>
        ) : (
          <span key={i} className="font-mono text-muted-foreground">
            {t}
            {schema.format && t === "string" ? `(${schema.format})` : ""}
          </span>
        ),
      )}
    />
  )
}

const Join = ({ items, sep = " | " }: { items: ReactNode[]; sep?: string }) => (
  <>{items.map((x, i) => <Fragment key={i}>{i > 0 && <span className="text-muted-foreground">{sep}</span>}{x}</Fragment>)}</>
)

/** Object properties as a table; anything else as a type label. */
function SchemaView({ schema }: { schema: Schema }) {
  if (schema.allOf) {
    return (
      <div className="space-y-2">
        {schema.allOf.map((s, i) =>
          s.$ref ? (
            <p key={i} className="text-sm">
              <TypeLabel schema={s} /> のすべての項目に加えて:
            </p>
          ) : (
            <SchemaView key={i} schema={s} />
          ),
        )}
      </div>
    )
  }
  if (!schema.properties) {
    return (
      <div className="text-sm">
        <TypeLabel schema={schema} />
        {schema.description && <span className="ml-2 text-muted-foreground"><Inline text={schema.description} /></span>}
      </div>
    )
  }
  const req = new Set(schema.required ?? [])
  return (
    <Table
      head={["項目", "型", "説明"]}
      rows={Object.entries(schema.properties).map(([k, v]) => [
        <Name key="n" name={k} required={req.has(k)} />,
        <span key="t">
          <TypeLabel schema={v} />
          {v.additionalProperties && typeof v.additionalProperties === "object" && (
            <span className="font-mono text-muted-foreground">
              {" "}(値: <TypeLabel schema={v.additionalProperties} />)
            </span>
          )}
        </span>,
        <div key="d" className="space-y-1">
          <Desc text={v.description} schema={v} />
          {v.properties && <SchemaView schema={v} />}
          {v.items?.properties && <SchemaView schema={v.items} />}
          {v.oneOf?.map((o, i) => o.properties && <SchemaView key={i} schema={o} />)}
        </div>,
      ])}
    />
  )
}

/** Inline `code` only. */
function Inline({ text }: { text: string }) {
  return (
    <>
      {text.split(/(`[^`]+`)/).map((part, i) =>
        part.startsWith("`") && part.endsWith("`") && part.length > 1 ? (
          <code key={i} className="rounded bg-muted px-1 py-0.5 font-mono text-[0.85em]">{part.slice(1, -1)}</code>
        ) : (
          <Fragment key={i}>{part}</Fragment>
        ),
      )}
    </>
  )
}

/** Paragraphs and "- " bullet lists, which is all the spec's descriptions use. */
function Markdown({ text }: { text: string }) {
  return (
    <div className="space-y-2 text-sm leading-relaxed text-muted-foreground">
      {text.split(/\n{2,}/).map((block, i) => {
        const lines = block.split("\n")
        if (lines.every((l) => l.startsWith("- "))) {
          return (
            <ul key={i} className="list-disc space-y-0.5 pl-5">
              {lines.map((l, j) => <li key={j}><Inline text={l.slice(2)} /></li>)}
            </ul>
          )
        }
        return <p key={i}><Inline text={block} /></p>
      })}
    </div>
  )
}
