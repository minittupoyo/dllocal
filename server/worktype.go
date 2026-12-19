package main

// workTypes maps DLsite work_type codes to API work types.
var workTypes = map[string]string{
	"ACN": "game", "QIZ": "game", "ADV": "game", "RPG": "game", "TBL": "game", "DNV": "game",
	"SLN": "game", "TYP": "game", "STG": "game", "PZL": "game", "ETC": "game",
	"MNG": "comic", "SCM": "comic", "WBT": "comic",
	"ICG": "illust",
	"NRE": "novel", "KSV": "novel",
	"MOV": "movie",
	"SOU": "voice",
	"MUS": "music",
	"TOL": "tool", "IMT": "tool", "AMT": "tool",
}

// legacyWorkTypeLabels maps the Japanese labels stored before work types were normalized.
var legacyWorkTypeLabels = map[string]string{
	"アクション": "game", "クイズ": "game", "アドベンチャー": "game", "ロールプレイング": "game", "テーブル": "game",
	"デジタルノベル": "game", "シミュレーション": "game", "タイピング": "game", "シューティング": "game",
	"パズル": "game", "その他ゲーム": "game",
	"マンガ": "comic", "劇画": "comic", "タテヨミ": "comic",
	"CG・イラスト": "illust",
	"ノベル": "novel", "官能小説": "novel",
	"動画": "movie",
	"ボイス・ASMR": "voice",
	"音楽": "music",
	"ツール/アクセサリ": "tool", "画像素材": "tool", "音素材": "tool",
}

func normalizeWorkType(code string) string {
	if t, ok := workTypes[code]; ok {
		return t
	}
	return "other"
}
