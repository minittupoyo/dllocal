import { Route, Routes } from "react-router"
import { PlayerBar } from "@/components/player-bar"
import { AuthGate } from "@/lib/auth"
import { LibraryProvider } from "@/lib/library"
import { usePlayer } from "@/lib/player"
import LoginPage from "@/pages/login-page"
import LibraryPage from "@/pages/library-page"
import WorkPage from "@/pages/work-page"
import DocsPage from "@/pages/docs-page"

export default function App() {
  const hasPlayer = !!usePlayer().track
  return (
    <AuthGate login={(onDone) => <LoginPage onDone={onDone} />}>
      <Shell hasPlayer={hasPlayer} />
    </AuthGate>
  )
}

function Shell({ hasPlayer }: { hasPlayer: boolean }) {
  return (
    <LibraryProvider>
      <div className={`min-h-svh ${hasPlayer ? "pb-28 sm:pb-20" : ""}`}>
        <Routes>
          <Route path="/" element={<LibraryPage />} />
          <Route path="/works/:id" element={<WorkPage />} />
          <Route path="/docs" element={<DocsPage />} />
          <Route path="*" element={<LibraryPage />} />
        </Routes>
      </div>
      <PlayerBar />
    </LibraryProvider>
  )
}
