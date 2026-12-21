package consumer

import "testing"

func TestCSVSafeCellLeadingWhitespaceBypass(t *testing.T) {
	for _, v := range []string{" =1+1", "\n=cmd", "\x00=1", "\xef\xbb\xbf=1", "  @SUM(A1)", " +1", "=1"} {
		if got := csvSafeCell(v); got != "'"+v {
			t.Errorf("%q not neutralised: %q", v, got)
		}
	}
	for _, v := range []string{"hello", "-12.5", "1e5", "a=b", ""} {
		if got := csvSafeCell(v); got != v {
			t.Errorf("%q changed: %q", v, got)
		}
	}
}
