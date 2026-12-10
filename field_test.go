package rtfwtf

import "testing"

func TestSafeURLRejectsObfuscatedSchemes(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"https", "https://example.com/a?x=1&y=2", "https://example.com/a?x=1&y=2"},
		{"relative", "/api/v1/assets/x.png", "/api/v1/assets/x.png"},
		{"fragment", "#section", "#section"},
		{"schemeless", "u", "u"},
		{"mailto", "mailto:a@example.com", "mailto:a@example.com"},
		{"javascript", "javascript:alert(1)", ""},
		{"javascript case", "JaVaScRiPt:alert(1)", ""},
		{"vbscript", "vbscript:msgbox(1)", ""},
		{"data", "data:text/html,<script>", ""},
		{"leading space", "  javascript:alert(1)  ", ""},
		{"raw tab", "java\tscript:alert(1)", ""},
		{"raw nul", "java\x00script:alert(1)", ""},
		{"raw del", "java\x7fscript:alert(1)", ""},
		{"numeric entity colon", "javascript&#58;alert(1)", ""},
		{"hex entity letter", "&#x6a;avascript:alert(1)", ""},
		{"named entity colon", "javascript&colon;alert(1)", ""},
		{"entity tab", "java&#9;script:alert(1)", ""},
		{"percent colon", "javascript%3Aalert(1)", ""},
		{"percent letter", "%6Aavascript:alert(1)", ""},
		{"percent newline", "java%0Ascript:alert(1)", ""},
		{"encoded data", "data%3Atext/html,foo", ""},
		{"encoded vbscript", "vb%73cript:msgbox(1)", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := safeURL(tc.in); got != tc.want {
				t.Fatalf("safeURL(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
