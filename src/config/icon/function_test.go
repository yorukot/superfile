package icon

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// InitIcon mutates package level icons, so the test restores them.
func TestInitIcon_NoNerdfontClearsWellKnownDirectoryIcons(t *testing.T) {
	wellKnown := map[string]*string{
		"Home": &Home, "Desktop": &Desktop, "Download": &Download, "Documents": &Documents,
		"Pictures": &Pictures, "Videos": &Videos, "Music": &Music, "Templates": &Templates,
		"PublicShare": &PublicShare, "Trash": &Trash,
	}
	saved := make(map[string]string, len(wellKnown))
	for name, ptr := range wellKnown {
		saved[name] = *ptr
	}
	savedFolder := Folders["folder"]
	t.Cleanup(func() {
		for name, ptr := range wellKnown {
			*ptr = saved[name]
		}
		Folders["folder"] = savedFolder
	})

	InitIcon(false, "")

	for name, ptr := range wellKnown {
		assert.Empty(t, *ptr, "%s icon must be empty when nerdfont is disabled", name)
	}
}
