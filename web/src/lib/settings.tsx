import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react"

export type BlurLevel = "off" | "r18" | "r15"
const KEY = "settings.blur"

const read = (): BlurLevel => {
  const v = localStorage.getItem(KEY)
  return v === "off" || v === "r15" ? v : "r18"
}

export function shouldBlur(age: string | null, level: BlurLevel = read()) {
  if (level === "off" || !age) return false
  return age === "R-18" || (level === "r15" && age === "R-15")
}

const Ctx = createContext<{ blur: BlurLevel; setBlur: (b: BlurLevel) => void } | null>(null)

export function SettingsProvider({ children }: { children: ReactNode }) {
  const [blur, setBlurState] = useState<BlurLevel>(read)
  const setBlur = useCallback((b: BlurLevel) => {
    localStorage.setItem(KEY, b)
    setBlurState(b)
  }, [])
  useEffect(() => {
    const onStorage = () => setBlurState(read())
    addEventListener("storage", onStorage)
    return () => removeEventListener("storage", onStorage)
  }, [])
  return <Ctx.Provider value={{ blur, setBlur }}>{children}</Ctx.Provider>
}

export const useSettings = () => useContext(Ctx)!
export const useBlur = (age: string | null) => shouldBlur(age, useSettings().blur)

export const BLUR_CLASS = "scale-110 blur-xl"
