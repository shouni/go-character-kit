package character

import (
	"slices"
	"strings"
	"testing"
)

func lookFixture() Character {
	seed := int64(7)
	return Character{
		ID: "hero", Name: "Hero", Seed: &seed,
		VisualCues:    []string{"short hair", "red coat"},
		ReferenceURL:  "gs://bucket/hero.png",
		ReferenceURLs: map[string]string{"3:4": "gs://bucket/hero-3x4.png"},
		Sheets:        map[string]string{SheetExpressions: "gs://bucket/hero-faces.png"},
		Looks: map[string]Look{
			"draft":  {AddCues: []string{"a lantern"}},
			"winter": {DropCues: []string{"red coat"}, AddCues: []string{"white coat"}, ReferenceURL: "gs://bucket/winter.png"},
		},
	}
}

func mustCharacters(t *testing.T, list ...Character) *Characters {
	t.Helper()
	chars, err := NewCharacters(list)
	if err != nil {
		t.Fatalf("NewCharacters: %v", err)
	}
	return chars
}

func TestLookKeepsTheCharacterAndReplacesTheOutfit(t *testing.T) {
	got := mustCharacters(t, lookFixture()).GetCharacter(" HERO@Winter ")
	if got == nil {
		t.Fatal("look not found")
	}
	if got.ID != "hero@winter" || got.Name != "Hero" || got.Seed == nil || *got.Seed != 7 {
		t.Errorf("identity not kept: %+v", got)
	}
	if want := []string{"short hair", "white coat"}; !slices.Equal(got.VisualCues, want) {
		t.Errorf("VisualCues = %q, want %q", got.VisualCues, want)
	}
	// Every image of the character shows the outfit this look replaces.
	if url := got.ReferenceURLFor("3:4"); url != "gs://bucket/winter.png" {
		t.Errorf("ReferenceURLFor(3:4) = %q, want the look's own image", url)
	}
	if url := got.SheetURL(SheetExpressions); url != "" {
		t.Errorf("SheetURL = %q, want none", url)
	}
}

func TestLookWithoutImageUsesTheCharactersImages(t *testing.T) {
	got := mustCharacters(t, lookFixture()).GetCharacter("hero@draft")
	if got == nil {
		t.Fatal("look not found")
	}
	if got.ReferenceURLFor("3:4") != "gs://bucket/hero-3x4.png" || got.SheetURL(SheetExpressions) == "" {
		t.Errorf("the character's images were not used: %+v", got)
	}
}

func TestLookIsNotACharacterOfItsOwn(t *testing.T) {
	chars := mustCharacters(t, lookFixture())
	if chars.Len() != 1 || len(chars.All()) != 1 {
		t.Errorf("Len = %d, All = %d, want 1 and 1", chars.Len(), len(chars.All()))
	}
	for _, id := range []string{"hero@summer", "hero@", "@winter", "other@winter"} {
		if got := chars.GetCharacter(id); got != nil {
			t.Errorf("GetCharacter(%q) = %q, want nil", id, got.ID)
		}
	}
}

func TestLooksFollowTheSeedOverride(t *testing.T) {
	chars := mustCharacters(t, lookFixture())
	if got := chars.WithSeedOverride("hero", 99).GetCharacter("hero@winter"); got.Seed == nil || *got.Seed != 99 {
		t.Errorf("Seed = %v, want 99", got.Seed)
	}
	if chars.WithSeedOverride("hero@winter", 99) != chars {
		t.Error("a look ID must match no character in WithSeedOverride")
	}
}

func TestLooksAreCopied(t *testing.T) {
	input := lookFixture()
	chars := mustCharacters(t, input)
	input.Looks["winter"].AddCues[0] = "changed"
	chars.All()[0].Looks["winter"].AddCues[0] = "changed"
	chars.GetCharacter("hero@winter").VisualCues[0] = "changed"
	if got := chars.GetCharacter("hero@winter").VisualCues; !slices.Equal(got, []string{"short hair", "white coat"}) {
		t.Errorf("VisualCues = %q: a caller changed the collection", got)
	}
	if got := chars.All()[0].Looks["winter"].AddCues[0]; got != "white coat" {
		t.Errorf("AddCues = %q: a caller changed the collection", got)
	}
}

func TestParseCharactersReadsLooks(t *testing.T) {
	const roster = `[{"id":"hero","name":"Hero","visual_cues":["a"],"looks":{"winter":{%s}}}]`
	chars, err := ParseCharacters([]byte(strings.Replace(roster, "%s", `"add_cues":["b"]`, 1)))
	if err != nil {
		t.Fatalf("ParseCharacters: %v", err)
	}
	if got := chars.GetCharacter("hero@winter"); got == nil || !slices.Equal(got.VisualCues, []string{"a", "b"}) {
		t.Errorf("look = %+v", got)
	}
	if _, err := ParseCharacters([]byte(strings.Replace(roster, "%s", `"add_cue":["b"]`, 1))); err == nil {
		t.Error("an unknown field in a look must be refused")
	}
}

func TestLookValidation(t *testing.T) {
	tests := map[string]struct {
		change func(*Character)
		want   string
	}{
		"separator in the character ID":   {func(c *Character) { c.ID = "he@ro" }, "separates a look name"},
		"upper-case look name":            {func(c *Character) { c.Looks = map[string]Look{"Winter": {}} }, "invalid looks key"},
		"empty look name":                 {func(c *Character) { c.Looks = map[string]Look{"": {}} }, "invalid looks key"},
		"dropped cue the character lacks": {func(c *Character) { c.Looks = map[string]Look{"x": {DropCues: []string{"blue coat"}}} }, "drop_cues names no visual cue"},
		"empty added cue":                 {func(c *Character) { c.Looks = map[string]Look{"x": {AddCues: []string{" "}}} }, "add_cues has an empty entry"},
		"no cues left":                    {func(c *Character) { c.Looks = map[string]Look{"x": {DropCues: c.VisualCues}} }, "leaves no visual cues"},
		"sheets without a reference image": {func(c *Character) {
			c.Looks = map[string]Look{"x": {Sheets: map[string]string{SheetOutfit: "gs://b/o.png"}}}
		}, "need its reference_url"},
		"padded reference image": {func(c *Character) { c.Looks = map[string]Look{"x": {ReferenceURL: " gs://b/x.png"}} }, "leading or trailing whitespace"},
		"unknown sheet kind": {func(c *Character) {
			c.Looks = map[string]Look{"x": {ReferenceURL: "gs://b/x.png", Sheets: map[string]string{"hat": "gs://b/h.png"}}}
		}, "unknown sheets kind"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			char := lookFixture()
			tt.change(&char)
			_, err := NewCharacters([]Character{char})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}
