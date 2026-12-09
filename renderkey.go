package rtfwtf

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
)

// rendererVersion must change whenever output bytes, diagnostics or their
// meaning change for the same input and options. Internal refactors that keep
// output byte-identical do not need a bump. Bump on suspicion: a false bump
// costs a re-render, a missing bump costs stale HTML.
const rendererVersion = "1"

func computeRenderKey(o options) string {
	h := sha256.New()
	h.Write([]byte("rtfwtf\x00"))
	h.Write([]byte(rendererVersion))
	h.Write([]byte{0})
	h.Write([]byte("primary=" + o.format.String()))
	h.Write([]byte{0})
	sorted := append([]Format(nil), o.formats...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	for _, f := range sorted {
		h.Write([]byte(f.String()))
		h.Write([]byte{0})
	}
	h.Write([]byte("strict=" + strconv.FormatBool(o.strict)))
	h.Write([]byte{0})
	h.Write([]byte("keep=" + strconv.FormatBool(o.keepUnsupportedImages)))
	h.Write([]byte{0})
	h.Write([]byte("handler=" + strconv.FormatBool(o.imageHandler != nil)))
	h.Write([]byte{0})
	for _, v := range []int64{
		o.limits.MaxInputBytes,
		int64(o.limits.MaxOutputBytes),
		int64(o.limits.MaxDepth),
		int64(o.limits.MaxGroups),
		int64(o.limits.MaxImageBytes),
	} {
		h.Write([]byte(strconv.FormatInt(v, 10)))
		h.Write([]byte{0})
	}
	for _, part := range o.renderKeyParts {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}
