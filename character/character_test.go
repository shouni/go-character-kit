package character

import (
	"strings"
	"testing"
)

func validList() []Character {
	seed := int64(10001)
	return []Character{
		{
			ID:           "zundamon",
			Name:         "Zundamon",
			ReferenceURL: "gs://bucket/zundamon.png",
			ReferenceURLs: map[string]string{
				"16:9": "gs://bucket/zundamon-16x9.png",
			},
			VisualCues: []string{"green hair"},
			Seed:       &seed,
			IsDefault:  true,
		},
		{
			ID:           "metan",
			Name:         "Metan",
			ReferenceURL: "gs://bucket/metan.png",
			VisualCues:   []string{"purple hair"},
		},
	}
}

func mustNewCharacters(t *testing.T, list []Character) *Characters {
	t.Helper()
	chars, err := NewCharacters(list)
	if err != nil {
		t.Fatalf("NewCharacters() error = %v", err)
	}
	return chars
}

func TestNewCharactersBuildsListAndLookup(t *testing.T) {
	t.Parallel()

	chars := mustNewCharacters(t, validList())

	if got := chars.Len(); got != 2 {
		t.Fatalf("Len() = %d, want 2", got)
	}
	if got := len(chars.All()); got != 2 {
		t.Fatalf("len(All()) = %d, want 2", got)
	}
	if got := chars.GetCharacter("ZUNDAMON"); got == nil || got.ID != "zundamon" {
		t.Fatalf("GetCharacter(\"ZUNDAMON\") = %+v, want zundamon", got)
	}
	def := chars.GetDefault()
	if def == nil || def.ID != "zundamon" {
		t.Fatalf("GetDefault() = %+v, want zundamon", def)
	}
	if def.Seed == nil || *def.Seed != 10001 {
		t.Fatalf("GetDefault().Seed = %v, want 10001", def.Seed)
	}
	if got := chars.GetCharacterWithDefault("metan"); got == nil || got.ID != "metan" {
		t.Fatalf("GetCharacterWithDefault(\"metan\") = %+v, want metan", got)
	}
	if got := chars.GetCharacterWithDefault(""); got == nil || got.ID != "zundamon" {
		t.Fatalf("GetCharacterWithDefault(\"\") = %+v, want default zundamon", got)
	}
	if got := chars.GetCharacter("unknown"); got != nil {
		t.Fatalf("GetCharacter(\"unknown\") = %+v, want nil", got)
	}
}

func TestParseCharactersBuildsListAndLookup(t *testing.T) {
	t.Parallel()

	chars, err := ParseCharacters([]byte(`[
		{
			"id": "zundamon",
			"name": "Zundamon",
			"reference_url": "gs://bucket/zundamon.png",
			"reference_urls": {"16:9": "gs://bucket/zundamon-16x9.png"},
			"visual_cues": ["green hair"],
			"seed": 10001,
			"is_default": true
		}
	]`))
	if err != nil {
		t.Fatalf("ParseCharacters() error = %v", err)
	}

	if got := chars.Len(); got != 1 {
		t.Fatalf("Len() = %d, want 1", got)
	}
	if got := chars.GetCharacter("ZUNDAMON"); got == nil || got.ID != "zundamon" {
		t.Fatalf("GetCharacter(\"ZUNDAMON\") = %+v, want zundamon", got)
	}
	def := chars.GetDefault()
	if def == nil || def.ID != "zundamon" || def.Seed == nil || *def.Seed != 10001 {
		t.Fatalf("GetDefault() = %+v, want zundamon with seed 10001", def)
	}
	if got := chars.GetCharacterWithDefault(""); got == nil || got.ID != "zundamon" {
		t.Fatalf("GetCharacterWithDefault(\"\") = %+v, want default zundamon", got)
	}
}

// A misspelled field name must not be skipped silently. Skipping it only leaves Seed nil or
// drops the ratio-specific reference to the default, and the output changes without a word.
func TestParseCharactersRejectsUnknownFields(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"sead":           `[{"id":"a","name":"A","reference_url":"gs://b/a.png","visual_cues":["x"],"sead":1}]`,
		"referense_urls": `[{"id":"a","name":"A","reference_url":"gs://b/a.png","visual_cues":["x"],"referense_urls":{"16:9":"gs://b/w.png"}}]`,
		"is_defalt":      `[{"id":"a","name":"A","reference_url":"gs://b/a.png","visual_cues":["x"],"is_defalt":true}]`,
		"trailing data":  `[{"id":"a","name":"A","reference_url":"gs://b/a.png","visual_cues":["x"]}] {"id":"b"}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseCharacters([]byte(body)); err == nil {
				t.Fatalf("ParseCharacters() error = nil, want an error for %s", name)
			}
		})
	}
}

// ID matching must ignore surrounding whitespace. IDs come from AI output such as recipes and
// scripts, and without this every caller would write GetCharacter(strings.TrimSpace(id)).
func TestLookupIgnoresSurroundingWhitespace(t *testing.T) {
	t.Parallel()

	chars, err := NewCharacters(validList())
	if err != nil {
		t.Fatalf("NewCharacters() error = %v", err)
	}
	if got := chars.GetCharacter("  Zundamon\n"); got == nil || got.ID != "zundamon" {
		t.Errorf("GetCharacter(padded) = %+v, want zundamon", got)
	}
	if got := chars.WithSeedOverride(" zundamon ", 7); got == chars || *got.GetCharacter("zundamon").Seed != 7 {
		t.Errorf("WithSeedOverride(padded) did not override the seed")
	}
}

func TestParseCharactersRejectsInvalidJSON(t *testing.T) {
	t.Parallel()

	if _, err := ParseCharacters([]byte(`{not json`)); err == nil {
		t.Fatal("ParseCharacters() error = nil, want JSON parse error")
	}
}

func TestNewCharactersCopiesInput(t *testing.T) {
	t.Parallel()

	list := validList()
	chars := mustNewCharacters(t, list)

	// Mutating the input slice does not affect the collection.
	list[0].Name = "mutated"
	list[0].VisualCues[0] = "mutated"
	list[0].ReferenceURLs["16:9"] = "mutated"
	*list[0].Seed = -1

	got := chars.GetCharacter("zundamon")
	if got.Name != "Zundamon" {
		t.Errorf("Name = %q, want Zundamon", got.Name)
	}
	if got.VisualCues[0] != "green hair" {
		t.Errorf("VisualCues[0] = %q, want green hair", got.VisualCues[0])
	}
	if got.ReferenceURLs["16:9"] != "gs://bucket/zundamon-16x9.png" {
		t.Errorf("ReferenceURLs[16:9] = %q, want original URL", got.ReferenceURLs["16:9"])
	}
	if got.Seed == nil || *got.Seed != 10001 {
		t.Errorf("Seed = %v, want 10001", got.Seed)
	}
}

func TestAccessorsReturnCopies(t *testing.T) {
	t.Parallel()

	chars := mustNewCharacters(t, validList())

	// Mutating the returned values does not affect the collection.
	all := chars.All()
	all[0].Name = "mutated"
	all[0].VisualCues[0] = "mutated"

	got := chars.GetCharacter("zundamon")
	got.Name = "mutated"
	got.VisualCues[0] = "mutated"
	*got.Seed = -1

	def := chars.GetDefault()
	if def.Name != "Zundamon" || def.VisualCues[0] != "green hair" || *def.Seed != 10001 {
		t.Errorf("GetDefault() = %+v, want unmodified zundamon", def)
	}
	if name := chars.All()[0].Name; name != "Zundamon" {
		t.Errorf("All()[0].Name = %q, want Zundamon", name)
	}
}

func TestWithSeedOverride(t *testing.T) {
	t.Parallel()

	chars := mustNewCharacters(t, validList())

	overridden := chars.WithSeedOverride("ZUNDAMON", 999)

	if overridden == nil {
		t.Fatal("WithSeedOverride() = nil")
	}
	if seed := overridden.GetCharacter("zundamon").Seed; seed == nil || *seed != 999 {
		t.Errorf("overridden zundamon Seed = %v, want 999", seed)
	}
	// Other characters and the original collection stay unchanged.
	if seed := overridden.GetCharacter("metan").Seed; seed != nil {
		t.Errorf("metan Seed = %v, want nil", seed)
	}
	if seed := chars.GetCharacter("zundamon").Seed; seed == nil || *seed != 10001 {
		t.Errorf("original zundamon Seed = %v, want 10001", seed)
	}
}

func TestWithSeedOverrideUnknownIDReturnsReceiver(t *testing.T) {
	t.Parallel()

	chars := mustNewCharacters(t, validList())

	if got := chars.WithSeedOverride("unknown", 999); got != chars {
		t.Fatalf("WithSeedOverride(unknown) = %p, want receiver %p", got, chars)
	}
}

func TestNilReceiverSafety(t *testing.T) {
	t.Parallel()

	var chars *Characters
	if got := chars.Len(); got != 0 {
		t.Errorf("Len() = %d, want 0", got)
	}
	if got := chars.All(); got != nil {
		t.Errorf("All() = %v, want nil", got)
	}
	if got := chars.GetCharacter("zundamon"); got != nil {
		t.Errorf("GetCharacter() = %v, want nil", got)
	}
	if got := chars.GetDefault(); got != nil {
		t.Errorf("GetDefault() = %v, want nil", got)
	}
	if got := chars.GetCharacterWithDefault("zundamon"); got != nil {
		t.Errorf("GetCharacterWithDefault() = %v, want nil", got)
	}
	if got := chars.WithSeedOverride("zundamon", 1); got != nil {
		t.Errorf("WithSeedOverride() = %v, want nil", got)
	}
}

func TestCharacterReferenceURLForPrefersAspectRatioMatch(t *testing.T) {
	t.Parallel()

	char := Character{
		ID:           "tsumugi",
		ReferenceURL: "gs://bucket/tsumugi-16x9.png",
		ReferenceURLs: map[string]string{
			"9:16": "gs://bucket/tsumugi-9x16.png",
			"1:1":  "gs://bucket/tsumugi-1x1.png",
		},
	}

	if got := char.ReferenceURLFor("9:16"); got != "gs://bucket/tsumugi-9x16.png" {
		t.Errorf("ReferenceURLFor(9:16) = %q", got)
	}
	if got := char.ReferenceURLFor("1:1"); got != "gs://bucket/tsumugi-1x1.png" {
		t.Errorf("ReferenceURLFor(1:1) = %q", got)
	}
}

func TestCharacterReferenceURLForFallsBackWhenAspectRatioMissing(t *testing.T) {
	t.Parallel()

	char := Character{
		ID:           "tsumugi",
		ReferenceURL: "gs://bucket/tsumugi-16x9.png",
		ReferenceURLs: map[string]string{
			"9:16": "gs://bucket/tsumugi-9x16.png",
		},
	}

	// No "4:3" entry, and no aspect ratio requested at all: both fall back to ReferenceURL.
	if got := char.ReferenceURLFor("4:3"); got != "gs://bucket/tsumugi-16x9.png" {
		t.Errorf("ReferenceURLFor(4:3) = %q, want fallback", got)
	}
	if got := char.ReferenceURLFor(""); got != "gs://bucket/tsumugi-16x9.png" {
		t.Errorf("ReferenceURLFor(\"\") = %q, want fallback", got)
	}
}

func TestCharacterReferenceURLForNilCharacterReturnsEmpty(t *testing.T) {
	t.Parallel()

	var char *Character
	if got := char.ReferenceURLFor("9:16"); got != "" {
		t.Errorf("ReferenceURLFor() = %q, want empty", got)
	}
}

// A new character has no image yet: her first design sheet is drawn from visual_cues alone.
func TestCharacterWithoutReferenceImageIsAccepted(t *testing.T) {
	t.Parallel()

	chars, err := ParseCharacters([]byte(`[{"id":"newcomer","name":"Newcomer","visual_cues":["silver hair"]}]`))
	if err != nil {
		t.Fatalf("ParseCharacters() error = %v, want a character without reference_url accepted", err)
	}
	char := chars.GetCharacter("newcomer")
	for _, ratio := range []string{"", "16:9"} {
		if got := char.ReferenceURLFor(ratio); got != "" {
			t.Errorf("ReferenceURLFor(%q) = %q, want empty", ratio, got)
		}
	}
}

func TestSheetsAreLookedUpByKind(t *testing.T) {
	t.Parallel()

	chars, err := ParseCharacters([]byte(`[{"id":"newcomer","name":"Newcomer","visual_cues":["silver hair"],
		"reference_url":"gs://b/newcomer.png","sheets":{"parts":"gs://b/newcomer-parts.png","parts2":"gs://b/newcomer-armor.png"}}]`))
	if err != nil {
		t.Fatalf("ParseCharacters() error = %v", err)
	}
	char := chars.GetCharacter("newcomer")
	if got := char.SheetURL(SheetParts); got != "gs://b/newcomer-parts.png" {
		t.Errorf("SheetURL(parts) = %q", got)
	}
	if got := char.SheetURL(SheetParts2); got != "gs://b/newcomer-armor.png" {
		t.Errorf("SheetURL(parts2) = %q", got)
	}
	if got := char.SheetURL(SheetExpressions); got != "" {
		t.Errorf("SheetURL(expressions) = %q, want empty for a sheet not drawn yet", got)
	}
	var none *Character
	if got := none.SheetURL(SheetParts); got != "" {
		t.Errorf("nil SheetURL = %q, want empty", got)
	}

	// the collection is read-only: changing what All returns does not reach it
	all := chars.All()
	all[0].Sheets[SheetParts] = "mutated"
	if got := chars.GetCharacter("newcomer").SheetURL(SheetParts); got != "gs://b/newcomer-parts.png" {
		t.Errorf("SheetURL after mutating All() = %q, want the original", got)
	}

	kinds := SheetKinds()
	kinds[0] = "mutated"
	if SheetKinds()[0] != SheetExpressions {
		t.Error("changing SheetKinds()'s result changed the accepted kinds")
	}
}

func TestNewCharactersValidation(t *testing.T) {
	t.Parallel()

	base := func(mutate func(list []Character)) []Character {
		list := validList()
		mutate(list)
		return list
	}

	tests := []struct {
		name    string
		list    []Character
		wantErr string
	}{
		{
			name:    "empty list",
			list:    []Character{},
			wantErr: "character definitions are empty",
		},
		{
			name:    "nil list",
			list:    nil,
			wantErr: "character definitions are empty",
		},
		{
			name:    "empty ID",
			list:    base(func(l []Character) { l[0].ID = "" }),
			wantErr: "character ID is empty",
		},
		{
			name:    "ID with surrounding whitespace",
			list:    base(func(l []Character) { l[0].ID = " zundamon " }),
			wantErr: "character ID has leading or trailing whitespace",
		},
		{
			name:    "case-insensitive duplicate ID",
			list:    base(func(l []Character) { l[1].ID = "ZUNDAMON" }),
			wantErr: "duplicate character ID",
		},
		{
			name:    "empty name",
			list:    base(func(l []Character) { l[0].Name = " " }),
			wantErr: "character name is empty",
		},
		{
			// A whitespace-only value is a typo, not "no reference" (an empty string is allowed)
			name:    "whitespace-only reference URL",
			list:    base(func(l []Character) { l[0].ReferenceURL = " " }),
			wantErr: "reference_url has leading or trailing whitespace",
		},
		{
			name:    "empty visual_cues",
			list:    base(func(l []Character) { l[0].VisualCues = nil }),
			wantErr: "visual_cues is empty",
		},
		{
			name:    "invalid aspect-ratio key",
			list:    base(func(l []Character) { l[0].ReferenceURLs = map[string]string{"16x9": "gs://bucket/a.png"} }),
			wantErr: "invalid reference_urls aspect-ratio key",
		},
		{
			name:    "reference URL with surrounding whitespace",
			list:    base(func(l []Character) { l[0].ReferenceURL = " gs://bucket/a.png " }),
			wantErr: "reference_url has leading or trailing whitespace",
		},
		{
			name:    "reference_urls URL with surrounding whitespace",
			list:    base(func(l []Character) { l[0].ReferenceURLs = map[string]string{"16:9": "gs://bucket/a.png\n"} }),
			wantErr: "reference_urls URL has leading or trailing whitespace",
		},
		{
			name:    "reference_urls empty URL",
			list:    base(func(l []Character) { l[0].ReferenceURLs = map[string]string{"16:9": ""} }),
			wantErr: "reference_urls URL is empty",
		},
		{
			name:    "unknown sheets kind",
			list:    base(func(l []Character) { l[0].Sheets = map[string]string{"part": "gs://bucket/p.png"} }),
			wantErr: `unknown sheets kind (id: zundamon, kind: "part"): use one of expressions, outfit, parts, parts2`,
		},
		{
			name:    "sheets empty URL",
			list:    base(func(l []Character) { l[0].Sheets = map[string]string{SheetParts: ""} }),
			wantErr: "sheets URL is empty",
		},
		{
			name:    "sheets URL with surrounding whitespace",
			list:    base(func(l []Character) { l[0].Sheets = map[string]string{SheetOutfit: " gs://bucket/o.png"} }),
			wantErr: "sheets URL has leading or trailing whitespace",
		},
		{
			name:    "multiple defaults",
			list:    base(func(l []Character) { l[1].IsDefault = true }),
			wantErr: "more than one default character: zundamon, metan",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := NewCharacters(tt.list)
			if err == nil {
				t.Fatal("NewCharacters() error = nil, want validation error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("NewCharacters() error = %q, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}
