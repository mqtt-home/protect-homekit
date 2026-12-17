package bridge

import (
	"strings"
	"testing"
)

func TestFrameArgsDecodeWithOneThreadBeforeTheInput(t *testing.T) {
	args := frameArgs("rtsps://nvr:7441/alias?enableSrtp")
	joined := strings.Join(args, " ")

	input := strings.Index(joined, " -i rtsps://nvr:7441/alias?enableSrtp ")
	if input < 0 {
		t.Fatalf("no input in %q", joined)
	}
	// Input options only count when they come before -i.
	for _, option := range []string{"-threads 1", "-probesize 32768", "-analyzeduration 0", "-rtsp_transport tcp"} {
		if at := strings.Index(joined, option); at < 0 || at > input {
			t.Errorf("%q has to come before the input: %q", option, joined)
		}
	}
	if !strings.HasSuffix(joined, "-frames:v 1 -q:v 4 -c:v mjpeg -f image2pipe pipe:1") {
		t.Errorf("unexpected output options: %q", joined)
	}
}
