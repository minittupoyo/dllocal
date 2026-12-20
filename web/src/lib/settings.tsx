import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react"

export type BlurLevel = "off" | "r18" | "r15"
export type HideLevel = "off" | "r18" | "r18r15"
const KEY = "settings.blur"
const HIDE_KEY = "settings.hide"

const read = (): BlurLevel => {
  const v = localStorage.getItem(KEY)
  return v === "off" || v === "r15" ? v : "r18"
}

const readHide = (): HideLevel => {
  const v = localStorage.getItem(HIDE_KEY)
  return v === "r18" || v === "r18r15" ? v : "off"
}

/** "r18" hides R-18 only, "r18r15" hides R-18 and R-15. */
export function shouldHide(age: string | null, level: HideLevel) {
  if (level === "off" || !age) return false
  return age === "R-18" || (level === "r18r15" && age === "R-15")
}

export function shouldBlur(age: string | null, level: BlurLevel = read()) {
  if (level === "off" || !age) return false
  return age === "R-18" || (level === "r15" && age === "R-15")
}

const Ctx = createContext<{
  blur: BlurLevel
  setBlur: (b: BlurLevel) => void
  hide: HideLevel
  setHide: (h: HideLevel) => void
} | null>(null)

export function SettingsProvider({ children }: { children: ReactNode }) {
  const [blur, setBlurState] = useState<BlurLevel>(read)
  const setBlur = useCallback((b: BlurLevel) => {
    localStorage.setItem(KEY, b)
    setBlurState(b)
  }, [])
  const [hide, setHideState] = useState<HideLevel>(readHide)
  const setHide = useCallback((h: HideLevel) => {
    localStorage.setItem(HIDE_KEY, h)
    setHideState(h)
  }, [])
  useEffect(() => {
    const onStorage = () => {
      setBlurState(read())
      setHideState(readHide())
    }
    addEventListener("storage", onStorage)
    return () => removeEventListener("storage", onStorage)
  }, [])
  return <Ctx.Provider value={{ blur, setBlur, hide, setHide }}>{children}</Ctx.Provider>
}

export const useSettings = () => useContext(Ctx)!
export const useBlur = (age: string | null) => shouldBlur(age, useSettings().blur)

export const BLUR_CLASS = "scale-110 blur-xl"
