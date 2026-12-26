# 🎨 Go Character Kit

[![CI](https://github.com/shouni/go-character-kit/actions/workflows/ci.yml/badge.svg)](https://github.com/shouni/go-character-kit/actions/workflows/ci.yml)
[![Status](https://img.shields.io/badge/Status-Active-brightgreen)](#)
[![Language](https://img.shields.io/badge/Language-Go-blue)](https://go.dev/)
[![Go Version](https://img.shields.io/github/go-mod/go-version/shouni/go-character-kit)](https://go.dev/)
[![GitHub tag (latest by date)](https://img.shields.io/github/v/tag/shouni/go-character-kit)](https://github.com/shouni/go-character-kit/tags)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Go Reference](https://pkg.go.dev/badge/github.com/shouni/go-character-kit.svg)](https://pkg.go.dev/github.com/shouni/go-character-kit)

[English](README.md) | 日本語

## 🚀 概要 (About) - Seed と参照アセットを固定して、キャラクターをぶれさせない

**Go Character Kit** は、画像生成・漫画生成ワークフローで利用する **キャラクターDNA** を、JSON 定義として安全に読み込み・検証・参照するための小さな Go ライブラリです。

キャラクターごとの **Seed値**、**参照アセットURL**、**VisualCues/外見指示**、**デフォルトキャラクター** を一元管理し、生成パイプライン側から安定して利用できる形に整えます。

---

## ✨ 提供機能 (Features)

* **🧬 Character DNA Definition**:
  * `id` / `name` / `seed` / `reference_url` / `reference_urls` / `visual_cues` をまとめて定義し、キャラクターの一貫性維持に必要な情報を扱います。
* **🔒 Immutable Collection**:
  * `Characters` は構築時に検証・複製され、以降は読み取り専用です。参照系APIはコピーを返すため、利用側から内部状態を壊せません。
* **🔍 Safe Lookup Helpers**:
  * ID 検索（大小文字を吸収）、未指定時のデフォルトキャラクター fallback、アスペクト比別参照URLの解決（`ReferenceURLFor`）、Seed差し替え済み集合の派生（`WithSeedOverride`）を提供します。
* **🛡 Validation First**:
  * 設定ミスをパース時に検出します（詳細は[バリデーション](#-バリデーション-validation)）。
* **🔄 Live Reload Without I/O**:
  * `Live` は常駐プロセスの現在のロスターを持ち、定義が変わったら差し替えます。読み込みやパースに失敗したときは最後に読めたロスターを使い続けます。キット自身は I/O を行わず、バイト列は呼び出し側が渡します。
* **📦 Embedded Character Assets**:
  * `assets` パッケージから、リポジトリ同梱のキャラクター定義JSONを `go:embed` されたデータとして読み込めます。

---

## 🎨 キャラクター定義 (Character Definition)

キャラクターは JSON 配列として定義します。

```json
[
  {
    "id": "zundamon",
    "name": "Zundamon",
    "seed": 10001,
    "reference_url": "gs://bucket/zundamon.png",
    "reference_urls": {
      "16:9": "gs://bucket/zundamon-16x9.png",
      "9:16": "gs://bucket/zundamon-9x16.png"
    },
    "visual_cues": [
      "vibrant emerald green hair",
      "soybean earmuffs",
      "strictly following the design from reference"
    ],
    "is_default": true
  }
]
```

| フィールド | 必須 | 内容 |
| --- | --- | --- |
| `id` | ✅ | キャラクターを識別する安定ID。前後の空白は許可されません。 |
| `name` | ✅ | 表示名・管理名。 |
| `visual_cues` | ✅ | 生成プロンプトへ注入する外見上の特徴。 |
| `reference_url` | - | 一貫性保持のための参照画像URL（既定のフォールバック）。`gs://...` などを指定可能。まだ画像のない新しいキャラクターは省略できます。最初の設定画は `visual_cues` だけで描き、`ReferenceURLFor` は `""` を返します。 |
| `reference_urls` | - | `"16:9"` のようなアスペクト比文字列をキーにした参照画像URL。`ReferenceURLFor` が生成対象と同じアスペクト比のエントリを優先して解決します。 |
| `sheets` | - | 種類ごとの補助の設定画。`expressions`（同じ顔で複数の表情）、`outfit`（衣装の前と後ろ）、`parts`（小物を単体で並べたもの）、`parts2`（場面によってだけ使う小物の 2 枚目）。全身の基準画像である `reference_url` とは別に持ち、まだ描いていない種類は `SheetURL(kind)` が `""` を返します。ほかのキーはエラーです。 |
| `looks` | - | 作品ごとの装い。名前をキーにします。[装い](#装い-looks)を参照。 |
| `seed` | - | キャラクターに紐づく任意の生成シード。 |
| `is_default` | - | fallback 用のデフォルトキャラクター。指定できるのは1人まで。 |

### 装い (Looks)

装いは、同じ人物の服や持ち物だけを変えたものです。違う所だけを書くので、顔や髪を直すと、どの装いにも反映されます。

```json
{
  "id": "hero",
  "name": "Hero",
  "visual_cues": ["short black hair", "red coat"],
  "reference_url": "gs://bucket/hero.png",
  "looks": {
    "winter": {
      "drop_cues": ["red coat"],
      "add_cues": ["long white coat", "brown shoulder bag"],
      "reference_url": "gs://bucket/hero-winter.png"
    }
  }
}
```

`GetCharacter("hero@winter")` は、その装いのキャラクターを同じ ID で返します。`All` と `Len` では 1 人として数えます。

* `drop_cues` には、キャラクターの特徴の文をそのまま書きます。元の文を変えると、装いも直すまで定義の読み込みがエラーになります。
* 装いに `reference_url` があれば、画像は装いのもの（`reference_urls` と `sheets` も含む）だけを使います。なければ元のキャラクターの画像を使うので、最初の設定画を描けます。
* 登録のない装いは見つからない扱いで、`GetCharacter` は nil を返します。
* 共有ファイルに `looks` を書く前に、読む側をすべて v1.7.0 以上にしてください。古い版は知らない項目を拒みます。

---

## 🚦 使い方 (Usage)

### 1. JSON から読み込む

```go
package main

import (
	"fmt"
	"log"

	"github.com/shouni/go-character-kit/character"
)

func main() {
	chars, err := character.ParseCharacters([]byte(`[
		{
			"id": "zundamon",
			"name": "Zundamon",
			"reference_url": "gs://bucket/zundamon.png",
			"visual_cues": ["green hair"],
			"seed": 10001,
			"is_default": true
		}
	]`))
	if err != nil {
		log.Fatal(err)
	}

	char := chars.GetCharacterWithDefault("ZUNDAMON")
	fmt.Println(char.ID, char.Name)
}
```

### 2. Go の構造体から初期化する

```go
chars, err := character.NewCharacters([]character.Character{
	{
		ID:           "zundamon",
		Name:         "Zundamon",
		ReferenceURL: "gs://bucket/zundamon.png",
		VisualCues:   []string{"green hair"},
		IsDefault:    true,
	},
})
```

### 3. 同梱キャラクター定義を読み込む

```go
chars, err := assets.LoadCharacters() // import "github.com/shouni/go-character-kit/assets"
```

### 4. 検索・派生ヘルパー

```go
chars.Len()                            // キャラクター数
chars.All()                            // 定義順の一覧（コピー）
chars.GetCharacter("ZUNDAMON")         // 大小文字を無視したID検索。無ければ nil
chars.GetDefault()                     // is_default のキャラクター。無ければ nil
chars.GetCharacter("hero@winter")      // 装いを着たキャラクター。なければ nil
chars.GetCharacterWithDefault("xxx")   // 見つからなければデフォルトに fallback
char.ReferenceURLFor("9:16")           // アスペクト比に合う参照URL。無ければ reference_url

// zundamon の Seed だけ差し替えた新しい集合を派生（元の集合は不変）
overridden := chars.WithSeedOverride("zundamon", 999)
```

### 5. 共有のロスターを稼働中に読み直す

`Live` を使うと、常駐サービスが再起動なしで定義ファイルの変更を拾えます。キット自身は何も読みません。ロスターの置き場所から現在の JSON を返す関数 `Source` を渡します。

```go
source := func(ctx context.Context) ([]byte, error) {
	return readRosterFromYourStore(ctx) // バケット、ファイル、設定サービスなど
}

// 初回の読み込みは厳格です。読めない・パースできないときはエラーを返します。
live, err := character.LoadLive(ctx, source)
if err != nil {
	log.Fatal(err)
}

// ctx が終わるまで 5 分ごとに確認します。プロセスのルートコンテキストで動かします。
go live.Watch(ctx, 5*time.Minute,
	character.OnReloadError(func(err error) { slog.Warn("roster reload failed", "error", err) }),
	character.OnReload(func(c *character.Characters) { slog.Info("roster reloaded", "count", c.Len()) }),
)

// 実行・リクエストごとに 1 回だけスナップショットを取り、最後までそれを使います。
chars := live.Current()
```

* **バイト列が変わっていなければパースし直しません。** 確認のたびに `Source` は読みますが、`Reload` は現在のロスターの元になったバイト列と比べます。
* **読み込みやパースに失敗したら、最後に読めたロスターを使い続けます。** 失敗は直るまで確認のたびに `OnReloadError` へ渡ります。厳格なのは `LoadLive` だけです。
* **個々のロスターは不変のままです。** 読み直しで差し替わるのは `Live` が持つポインタで、渡し済みの `*Characters` は変わりません。`Current` を 1 回だけ呼んだ実行は、最初の段から最後の段まで同じキャラクターを見ます。
* **`NewLive(chars)` は読み直しません**（`Reload` も `Watch` も何もしません）。組み込みの定義のように固定のロスター用で、利用側はどちらの場合も `*Live` を受け取れます。`Watch` は間隔が 0 以下でもすぐに戻り、すべてのメソッドは nil レシーバーでも安全です。

---

## 📦 パッケージ構成 (Package Structure)

| パッケージ | 内容 |
| --- | --- |
| `github.com/shouni/go-character-kit/character` | キャラクターのドメインモデル、初期化、JSONパース、検証、検索ヘルパー。 |
| `github.com/shouni/go-character-kit/assets` | `go:embed` された同梱キャラクター定義JSONの読み込み。 |

---

## 🛡 バリデーション (Validation)

`NewCharacters` / `ParseCharacters` は、初期化時に以下の設定ミスを検出します。

* キャラクター定義が空（空配列・nil）
* `id` / `name` / `visual_cues` の不足
* `reference_url` の前後の空白（空白だけの値も含む。省略は可）
* `id` の前後空白
* 大小文字を無視した重複ID
* `reference_urls` のアスペクト比キーの形式不正（`"16:9"` 形式のみ許可。`"16x9"` などのタイポを検出）
* `reference_urls` の空URL
* `sheets` の未知のキー（`expressions` / `outfit` / `parts` / `parts2` のみ）と、空・前後に空白のある URL
* `id` に含まれる `@` と、英小文字・数字・`-`・`_` 以外を使った `looks` のキー
* キャラクターにない特徴を指す `drop_cues`、特徴が 1 つも残らない装い、`reference_url` なしで `reference_urls` / `sheets` を持つ装い
* `is_default` が複数指定されている状態（該当IDをエラーメッセージに列挙）

---

## 📜 ライセンス (License)

このプロジェクトは [MIT License](LICENSE) の下で公開されています。
