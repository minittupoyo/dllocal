export type Schema = {
  $ref?: string
  type?: string | string[]
  format?: string
  description?: string
  enum?: unknown[]
  const?: unknown
  default?: unknown
  minimum?: number
  maximum?: number
  examples?: unknown[]
  items?: Schema
  properties?: Record<string, Schema>
  required?: string[]
  additionalProperties?: Schema | boolean
  oneOf?: Schema[]
  allOf?: Schema[]
}
export type Parameter = { $ref?: string; name: string; in: string; required?: boolean; description?: string; schema: Schema }
type Content = Record<string, { schema: Schema }>
export type Response = { $ref?: string; description: string; content?: Content; headers?: Record<string, { description?: string; schema: Schema }> }
export type Operation = {
  tags: string[]
  summary: string
  operationId: string
  description?: string
  parameters?: Parameter[]
  requestBody?: { description?: string; content: Content }
  responses: Record<string, Response>
  security?: unknown[]
}
export type Spec = {
  info: { title: string; version: string; description?: string }
  tags: { name: string; description?: string }[]
  paths: Record<string, Record<string, Operation>>
  components: {
    parameters: Record<string, Parameter>
    responses: Record<string, Response>
    schemas: Record<string, Schema>
  }
}

export const METHODS = ["get", "post", "put", "patch", "delete"] as const

export const refName = (ref: string) => ref.slice(ref.lastIndexOf("/") + 1)

export function resolve<T extends { $ref?: string }>(spec: Spec, x: T): T {
  if (!x.$ref) return x
  const [, , kind, name] = x.$ref.split("/") as [string, string, keyof Spec["components"], string]
  return spec.components[kind][name] as unknown as T
}

export const opAnchor = (method: string, path: string) => `op-${method}-${path.replace(/[^a-zA-Z0-9]+/g, "-")}`
export const schemaAnchor = (name: string) => `schema-${name}`
