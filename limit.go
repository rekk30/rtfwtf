package rtfwtf

// Hard caps that always apply, even with NoLimits. They exist to bound memory
// and recursion on hostile input, not to shape normal documents.
const (
	hardMaxDepth  = 10_000
	hardMaxGroups = 10_000_000
	// RTF defines nine list levels. Deeper values are clamped so a small
	// document cannot synthesise millions of lists.
	maxListLevel = 8
)

// Limits bounds one conversion. The zero value is NoLimits for byte counts and
// the hard caps for depth and groups.
type Limits struct {
	// MaxInputBytes rejects larger inputs. Zero means no limit.
	MaxInputBytes int64
	// MaxOutputBytes caps one requested output. Zero means no limit.
	MaxOutputBytes int
	// MaxDepth caps the group stack. Zero uses hardMaxDepth, values above it
	// are clamped.
	MaxDepth int
	// MaxGroups caps the number of groups processed. Zero uses hardMaxGroups,
	// values above it are clamped.
	MaxGroups int
	// MaxImageBytes caps one embedded image payload. Zero means no limit.
	MaxImageBytes int
}

// NoLimits disables the byte and image limits. The group caps still apply.
var NoLimits = Limits{}

// DefaultLimits are suitable for untrusted documents.
var DefaultLimits = Limits{
	MaxInputBytes:  256 << 20,
	MaxOutputBytes: 256 << 20,
	MaxDepth:       hardMaxDepth,
	MaxGroups:      hardMaxGroups,
	MaxImageBytes:  64 << 20,
}

func clamp(v, hard int) int {
	if v <= 0 || v > hard {
		return hard
	}
	return v
}
