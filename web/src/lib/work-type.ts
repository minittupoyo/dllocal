const LABELS: Record<string, string> = {
  game: "ゲーム",
  comic: "マンガ",
  illust: "CG・イラスト",
  novel: "ノベル",
  movie: "動画",
  voice: "ボイス・ASMR",
  music: "音楽",
  tool: "ツール",
  other: "その他",
}

export const workTypeLabel = (t: string) => LABELS[t] ?? t
