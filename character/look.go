package character

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// lookSeparator joins a character ID and a look name in a lookup ID ("hero@winter").
// Character IDs may not contain it.
const lookSeparator = "@"

// lookNamePattern is the form allowed as a looks key. Lower case only, because lookups ignore
// case, and no separator, so an ID splits in one way.
var lookNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// Look is one way a character is dressed for a particular work: the same person with a
// different outfit or prop. It holds only what differs from the character it belongs to, so a
// change to the character's face or hair reaches every look.
//
// A look is found with GetCharacter under "id@look". It is not a character of its own: All and
// Len do not count it.
type Look struct {
	// DropCues lists the character's visual cues this look leaves out. Each must be the exact
	// text of one of them: a cue reworded on the character would otherwise stay in the look
	// beside its replacement, and nothing would say so.
	DropCues []string `json:"drop_cues,omitempty"`
	// AddCues lists the visual cues this look adds, after the character's own.
	AddCues []string `json:"add_cues,omitempty"`
	// ReferenceURL is the look's own reference image. When it is set, every image comes from the
	// look: the character's ReferenceURLs and Sheets show the outfit the look replaces, and an
	// attached image outweighs the cues. When it is empty the character's images are used, which
	// is what drawing the look's first sheet needs.
	ReferenceURL string `json:"reference_url,omitempty"`
	// ReferenceURLs is Character.ReferenceURLs for the look. It needs ReferenceURL.
	ReferenceURLs map[string]string `json:"reference_urls,omitempty"`
	// Sheets is Character.Sheets for the look. It needs ReferenceURL.
	Sheets map[string]string `json:"sheets,omitempty"`
}

// clone returns a copy that also duplicates the reference-typed fields.
func (l Look) clone() Look {
	l.DropCues = slices.Clone(l.DropCues)
	l.AddCues = slices.Clone(l.AddCues)
	l.ReferenceURLs = maps.Clone(l.ReferenceURLs)
	l.Sheets = maps.Clone(l.Sheets)
	return l
}

// cues returns the character's visual cues as the look changes them.
func (l Look) cues(base []string) []string {
	cues := make([]string, 0, len(base)+len(l.AddCues))
	for _, cue := range base {
		if !slices.Contains(l.DropCues, cue) {
			cues = append(cues, cue)
		}
	}
	return append(cues, l.AddCues...)
}

// withLook returns the character wearing the named look, as a Character of its own.
func (c Character) withLook(name string, look Look) Character {
	worn := c.clone()
	look = look.clone()
	worn.ID = c.ID + lookSeparator + name
	worn.Looks = nil
	worn.VisualCues = look.cues(c.VisualCues)
	if look.ReferenceURL != "" {
		worn.ReferenceURL = look.ReferenceURL
		worn.ReferenceURLs = look.ReferenceURLs
		worn.Sheets = look.Sheets
	}
	return worn
}

// validateLooks detects configuration mistakes in a character's looks.
func validateLooks(char Character) error {
	for _, name := range slices.Sorted(maps.Keys(char.Looks)) {
		look := char.Looks[name]
		where := fmt.Sprintf("id: %s, look: %s", char.ID, name)
		if !lookNamePattern.MatchString(name) {
			return fmt.Errorf("invalid looks key (id: %s, key: %q): use lower-case letters, digits, \"-\" and \"_\"", char.ID, name)
		}
		for _, cue := range look.DropCues {
			if !slices.Contains(char.VisualCues, cue) {
				return fmt.Errorf("drop_cues names no visual cue of the character (%s): %q", where, cue)
			}
		}
		for _, cue := range look.AddCues {
			if strings.TrimSpace(cue) == "" {
				return fmt.Errorf("add_cues has an empty entry (%s)", where)
			}
		}
		if len(look.cues(char.VisualCues)) == 0 {
			return fmt.Errorf("the look leaves no visual cues (%s)", where)
		}
		if look.ReferenceURL == "" && len(look.ReferenceURLs)+len(look.Sheets) > 0 {
			return fmt.Errorf("reference_urls and sheets of a look need its reference_url (%s)", where)
		}
		if err := validateImages(look.ReferenceURL, look.ReferenceURLs, look.Sheets, where); err != nil {
			return err
		}
	}
	return nil
}
