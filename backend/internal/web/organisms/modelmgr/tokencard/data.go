// Package tokencard is the card of an optional download token of the model manager (Hugging Face, Civitai): its state and last
// characters, a form to set or replace it and a button to remove it. The token itself is never shown. It is a package of its own
// because package modelmgr is at its size limit.
package tokencard

// The name of the field of the token in the forms, and its limit (what the service accepts).
const (
	Field  = "token"
	maxLen = "512"
)

// CivitaiID is the id of the card of the Civitai token (the link a model that needs it points at).
const CivitaiID = "mm-civitai"

// Token is the state of a token: whether there is one (and its end), never its value.
type Token struct {
	Notice, Error string
	Configured    bool
	LastChars     string
	// Unavailable: the key store cannot be read.
	Unavailable bool
}

// card is what differs between the two tokens.
type card struct {
	id, name, route, label, prefix, unset, footer string
}

var (
	huggingFace = card{
		id: "mm-hf", name: "Hugging Face", route: "hf-token", label: "Hugging Face のトークン（ログインが要るモデル用）", prefix: "hf_…",
		unset:  "トークンは設定されていません（ログインや同意が要るモデル（例: LTX-2.5）の取得に使います。それ以外のカタログのモデルは、トークンなしで取得できます）。",
		footer: "トークンは OS の資格情報ストアに保存し、huggingface.co への最初の要求にだけ付けます（別のホストへの転送では外します）。画面には表示しません。",
	}
	civitai = card{
		id: CivitaiID, name: "Civitai", route: "civitai-token", label: "Civitai のトークン（API キー）", prefix: "Civitai の API キー",
		unset:  "トークンは設定されていません（Civitai から直接取得するモデルのうち、作者がログインを必須にしているものに使います。それ以外のカタログのモデルは、トークンなしで取得できます）。",
		footer: "トークンは OS の資格情報ストアに保存し、civitai.com への最初の要求にだけ Authorization ヘッダーで付けます（URL には入れず、別のホストへの転送では外します）。画面には表示しません。",
	}
)

func state(t Token) string {
	if t.LastChars == "" {
		return "トークンは設定済みです。"
	}
	return "トークンは設定済みです（末尾 " + t.LastChars + "）。"
}

func placeholder(c card, t Token) string {
	if t.Configured {
		return "置き換えるトークンを入力"
	}
	return c.prefix
}
