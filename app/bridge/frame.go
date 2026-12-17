package bridge

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/philipparndt/go-logger"
)

// frameGrab lets one frame grab run at a time. A grab peaks at about 60 MB;
// two overlapping ones (door and motion trigger of the timeline a few seconds
// apart) plus the bridge went over the memory limit of the pod, and the OOM
// kill takes the whole container down.
var frameGrab = make(chan struct{}, 1)

// frameArgs are the ffmpeg arguments for one picture from an RTSPS stream.
//
// Measured on the UniFi Access intercom (1200x1600 H.264), ffmpeg 6.1:
// with the default frame threads a grab peaks at 98 MB, with one thread at
// 63 MB and it is no slower, since only one frame is decoded. The small probe
// without analysing the stream brings it from 1.2 s down to 0.3 s.
func frameArgs(url string) []string {
	return []string{
		"-hide_banner", "-nostats",
		"-loglevel", "error",
		"-threads", "1",
		"-probesize", "32768",
		"-analyzeduration", "0",
		"-rtsp_transport", "tcp",
		"-i", url,
		"-map", "0:v:0",
		"-frames:v", "1",
		"-q:v", "4",
		"-c:v", "mjpeg",
		"-f", "image2pipe",
		"pipe:1",
	}
}

// StreamFrame grabs one picture from the camera's best RTSPS channel with
// ffmpeg. It decodes video, so it is meant for cameras whose NVR snapshot is
// too small (UniFi Access intercoms only deliver 270x360), not for regular
// tiles. Grabs run one after the other; a caller waits for its turn until ctx
// is done.
func (b *Bridge) StreamFrame(ctx context.Context, cameraID string) ([]byte, error) {
	url, camName, err := b.liveURL(cameraID, "high")
	if err != nil {
		return nil, err
	}

	select {
	case frameGrab <- struct{}{}:
		defer func() { <-frameGrab }()
	case <-ctx.Done():
		return nil, fmt.Errorf("ffmpeg frame of %s: waiting for another grab: %w", camName, ctx.Err())
	}

	cmd := exec.CommandContext(ctx, b.cfg.FFmpeg.Path, frameArgs(url)...)
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err = cmd.Run(); err != nil {
		return nil, fmt.Errorf("ffmpeg frame of %s: %w: %s", camName, err, strings.TrimSpace(stderr.String()))
	}
	if out.Len() == 0 {
		return nil, fmt.Errorf("ffmpeg frame of %s: no picture", camName)
	}
	logger.Debug("Grabbed stream frame", "camera", camName, "bytes", out.Len())
	return out.Bytes(), nil
}
