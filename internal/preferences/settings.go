package preferences

import (
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"strings"

	"github.com/astrojerms/doct/internal/strictjson"
)

// Reader holds the optional settings from the user's doct/settings.json.
// Zero width adapts to the display. A nil address keeps the server default.
type Reader struct {
	Theme        string  `json:"theme"`
	Density      string  `json:"density"`
	Width        int     `json:"width"`
	HideResolved bool    `json:"hide_resolved"`
	Confirm      bool    `json:"confirm"`
	Addr         *string `json:"addr"`
}

// Load reads only the user's settings, never a file relative to the document.
// Missing settings are normal; invalid settings must not apply in part.
func Load() (Reader, error) {
	settings := Reader{Theme: "system", Density: "automatic"}
	path, err := preferencePath("settings.json")
	if err != nil {
		return settings, nil // No absolute configuration directory.
	}
	if err := checkFile(path); errors.Is(err, os.ErrNotExist) {
		return settings, nil
	} else if err != nil {
		return Reader{}, err
	}
	f, err := os.Open(path)
	if err != nil {
		return Reader{}, err
	}
	defer f.Close()
	const limit = 16 << 10
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return Reader{}, err
	}
	if len(data) > limit {
		return Reader{}, fmt.Errorf("settings %q exceeds 16 KiB", path)
	}
	if strictjson.Decode(data, &settings, nil) != nil {
		// Do not echo untrusted keys or values from the profile.
		return Reader{}, fmt.Errorf("invalid settings %q: expected a JSON object with optional theme, density, width, hide_resolved, confirm and addr", path)
	}
	switch {
	case settings.Theme != "system" && settings.Theme != "light" && settings.Theme != "dark":
		return Reader{}, fmt.Errorf("invalid settings %q: theme must be system, light or dark", path)
	case settings.Density != "automatic" && settings.Density != "comfortable" && settings.Density != "compact":
		return Reader{}, fmt.Errorf("invalid settings %q: density must be automatic, comfortable or compact", path)
	case settings.Width != 0 && (settings.Width < 20 || settings.Width > 240):
		return Reader{}, fmt.Errorf("invalid settings %q: width must be 0 or 20–240 columns", path)
	case settings.Addr != nil && !loopback(*settings.Addr):
		return Reader{}, fmt.Errorf("invalid settings %q: addr must be a loopback address and port, e.g. 127.0.0.1:7331", path)
	}
	return settings, nil
}

// Even when HTTPS is explicitly enabled, only --addr may opt into a
// non-loopback bind. Keep the original host for certificate verification.
func loopback(addr string) bool {
	if port, ok := strings.CutPrefix(addr, "localhost:"); ok {
		addr = "127.0.0.1:" + port
	}
	ap, err := netip.ParseAddrPort(addr)
	ip := ap.Addr()
	return err == nil && ip.IsLoopback() && ip.Zone() == "" && !ip.Is4In6()
}
