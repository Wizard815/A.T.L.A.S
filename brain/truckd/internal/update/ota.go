package update

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

// Chunk is how many firmware bytes go in one `otad` frame: base64 of 128
// bytes plus the frame's own fields stays under the 240-byte limit.
const Chunk = 128

// ReplyWait is how long to wait for the bridge before sending a frame again.
var ReplyWait = 3 * time.Second

// OTAReply is the bridge's answer to `ota` and `otad`.
type OTAReply struct {
	OK   int    `json:"ok"`
	Next int64  `json:"next"`
	Done int    `json:"done"`
	Err  string `json:"err"`
}

// ParseOTAReply reads a bridge line; ok is false if it isn't an ota answer.
func ParseOTAReply(line string) (OTAReply, bool) {
	var f struct {
		M string `json:"m"`
		T string `json:"t"`
		OTAReply
	}
	if json.Unmarshal([]byte(line), &f) != nil || f.M != "bridge" || f.T != "ota" {
		return OTAReply{}, false
	}
	return f.OTAReply, true
}

// SendFirmware sends a staged firmware file to the bridge over the UART,
// one chunk at a time, each one answered before the next (the bridge writes
// it to its spare OTA slot). The bridge checks the whole file's SHA-256 before
// it boots the new firmware. send writes one line; replies carries the
// bridge's `ota` answers; progress (may be nil) gets the percent done.
func SendFirmware(ctx context.Context, st Staged, version string, send func(string) error, replies <-chan OTAReply, progress func(int)) error {
	f, err := os.Open(st.Part.Path)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	size := fi.Size()
	start, err := Offer(version, st, size)
	if err != nil {
		return err
	}
	wait := func(line string) (OTAReply, error) {
		for try := 0; try < 5; try++ {
			if err := send(line); err != nil {
				return OTAReply{}, err
			}
			select {
			case r := <-replies:
				if r.OK == 0 {
					return r, fmt.Errorf("update: the bridge refused the firmware: %s", r.Err)
				}
				return r, nil
			case <-time.After(ReplyWait):
			case <-ctx.Done():
				return OTAReply{}, ctx.Err()
			}
		}
		return OTAReply{}, errors.New("update: the bridge stopped answering; its old firmware keeps running")
	}
	r, err := wait(start)
	if err != nil {
		return err
	}
	buf := make([]byte, Chunk)
	last := -1
	for {
		if r.Done == 1 {
			return nil
		}
		off := r.Next
		if off < 0 || off > size {
			return fmt.Errorf("update: the bridge asked for byte %d of %d", off, size)
		}
		if off == size {
			return errors.New("update: the bridge has every byte but didn't say done")
		}
		n, err := f.ReadAt(buf, off)
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		b, _ := json.Marshal(map[string]any{"m": "bridge", "t": "otad", "o": off, "d": base64.StdEncoding.EncodeToString(buf[:n])})
		if r, err = wait(string(b)); err != nil {
			return err
		}
		if pct := int(r.Next * 100 / size); progress != nil && pct/10 != last/10 {
			last = pct
			progress(pct)
		}
	}
}
