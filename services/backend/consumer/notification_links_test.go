package consumer

import "testing"

func TestAppLink(t *testing.T) {
	const hostedDefault = "https://app.texau.com/jobs/1"

	if got := appLink("", "/jobs/1", hostedDefault); got != hostedDefault {
		t.Errorf("empty appURL: got %q, want hosted default %q", got, hostedDefault)
	}

	got := appLink("http://x:3000/", "/jobs/1", hostedDefault)
	const want = "http://x:3000/jobs/1"
	if got != want {
		t.Errorf("appLink(%q, %q) = %q, want %q", "http://x:3000/", "/jobs/1", got, want)
	}
}
