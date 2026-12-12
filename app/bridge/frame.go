package bridge

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/philipparndt/go-logger"
)

// StreamFrame grabs one picture from the camera's best RTSPS channel with
// ffmpeg. It takes a few seconds (until the next keyframe) and decodes video,
// so it is meant for cameras whose NVR snapshot is too small (UniFi Access
// intercoms only deliver 270x360), not for regular tiles.
func (b *Bridge) StreamFrame(ctx context.Context, cameraID string) ([]byte, error) {
	url, camName, err := b.liveURL(cameraID, "high")
	if err != nil {
		return nil, err
	}

	args := []string{
		"-hide_banner", "-nostats",
		"-loglevel", "error",
		"-rtsp_transport", "tcp",
		"-i", url,
		"-map", "0:v:0",
		"-frames:v", "1",
		"-q:v", "4",
		"-c:v", "mjpeg",
		"-f", "image2pipe",
		"pipe:1",
	}
	cmd := exec.CommandContext(ctx, b.cfg.FFmpeg.Path, args...)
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
