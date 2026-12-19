import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { ThemeProvider } from "next-themes"
import { BrowserRouter } from "react-router"
import "./index.css"
import App from "./App"
import { TooltipProvider } from "@/components/ui/tooltip"
import { PlayerProvider } from "@/lib/player"
import { SettingsProvider } from "@/lib/settings"
import { Toaster } from "@/components/ui/sonner"

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ThemeProvider attribute="class" defaultTheme="system" enableSystem disableTransitionOnChange>
      <TooltipProvider>
        <BrowserRouter>
          <SettingsProvider>
            <PlayerProvider>
              <App />
            </PlayerProvider>
          </SettingsProvider>
        </BrowserRouter>
      </TooltipProvider>
      <Toaster richColors />
    </ThemeProvider>
  </StrictMode>,
)
