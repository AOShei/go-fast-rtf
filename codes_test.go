package gofastrtf

import (
	"testing"

	gofastcore "github.com/AOShei/go-fast-core"
)

// TestSharedCodes: the events go-fast-core has codes for are raised with
// them; raw line breaks in the source are not control characters removed.
func TestSharedCodes(t *testing.T) {
	doc := extract(t, "{\\rtf1\\ansi\r\n{\\info{\\title T\\'01itle}}\r\nHello\r\nworld\\'01x \\u7? y {\\*\\mmath x}{\\*\\moMathPara y}\\par\r\n}", nil)
	want := map[string]string{
		gofastcore.WarnTextControlCharactersRemoved: "3 control characters with no meaning as text were removed from the text",
		gofastcore.WarnInputUnreadContent:           "2 equations",
	}
	got := map[string]string{}
	for _, w := range doc.Parts[0].Warnings {
		got[w.Code] = w.Message
	}
	for code, msg := range want {
		if got[code] != msg {
			t.Errorf("%s: %q, want %q (all: %v)", code, got[code], msg, doc.Parts[0].Warnings)
		}
	}
	// One equation: the singular, worded by core's UnreadContentMessage.
	one := extract(t, `{\rtf1\ansi x {\*\mmath y}\par}`, nil)
	if w, ok := warningOf(one.Parts[0].Warnings, gofastcore.WarnInputUnreadContent); !ok || w != "1 equation" {
		t.Errorf("one equation: %q", w)
	}
	if WarnControlCharsRemoved != gofastcore.WarnTextControlCharactersRemoved || WarnUnreadContent != gofastcore.WarnInputUnreadContent {
		t.Error("the deprecated names do not have the core values")
	}
}

// warningOf returns the message of the first warning with code.
func warningOf(ws []gofastcore.Warning, code string) (string, bool) {
	for _, w := range ws {
		if w.Code == code {
			return w.Message, true
		}
	}
	return "", false
}
