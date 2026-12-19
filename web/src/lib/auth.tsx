import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react"
import { api, UNAUTHORIZED } from "@/lib/api"
import { usePlayer } from "@/lib/player"

type State = "loading" | "login" | "ready"
type Auth = { required: boolean; logout: () => Promise<void> }

const Ctx = createContext<Auth>({ required: false, logout: async () => {} })
export const useAuth = () => useContext(Ctx)

export function AuthGate({ children, login }: { children: ReactNode; login: (onDone: () => void) => ReactNode }) {
  const [state, setState] = useState<State>("loading")
  const [required, setRequired] = useState(false)
  const player = usePlayer()

  const check = useCallback(
    () =>
      api
        .session()
        .then((s) => {
          setRequired(s.auth_required)
          setState(s.authenticated ? "ready" : "login")
        })
        .catch(() => setState("login")),
    [],
  )
  useEffect(() => void check(), [check])
  useEffect(() => {
    const on = () => setState("login")
    addEventListener(UNAUTHORIZED, on)
    return () => removeEventListener(UNAUTHORIZED, on)
  }, [])

  const logout = useCallback(async () => {
    player.stop()
    await api.logout().catch(() => {})
    setState("login")
  }, [player])

  if (state === "loading") return null
  if (state === "login") return <>{login(() => setState("ready"))}</>
  return <Ctx.Provider value={{ required, logout }}>{children}</Ctx.Provider>
}
