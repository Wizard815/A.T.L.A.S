package update

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/frame"
)

// fakeBridge does what bridge/src/main.cpp in D.A.S.H does with ota frames.
type fakeBridge struct {
	size    int64
	sha     string
	got     bytes.Buffer
	booted  bool
	replies chan OTAReply
	drop    int // drop every n-th reply, to test resends
	n       int
}

func (b *fakeBridge) send(line string) error {
	if len(line) > frame.Max {
		b.replies <- OTAReply{Err: "frame too big"}
		return nil
	}
	var f struct {
		T    string `json:"t"`
		Size int64  `json:"size"`
		SHA  string `json:"sha"`
		O    int64  `json:"o"`
		D    string `json:"d"`
	}
	json.Unmarshal([]byte(line), &f)
	var r OTAReply
	switch f.T {
	case "ota":
		b.size, b.sha = f.Size, f.SHA
		b.got.Reset()
		r = OTAReply{OK: 1}
	case "otad":
		if f.O != int64(b.got.Len()) {
			r = OTAReply{OK: 1, Next: int64(b.got.Len())}
			break
		}
		d, _ := base64.StdEncoding.DecodeString(f.D)
		b.got.Write(d)
		r = OTAReply{OK: 1, Next: int64(b.got.Len())}
		if int64(b.got.Len()) == b.size {
			h := sha256.Sum256(b.got.Bytes())
			if hex.EncodeToString(h[:]) != b.sha {
				r = OTAReply{Err: "sha doesn't match"}
			} else {
				r.Done, b.booted = 1, true
			}
		}
	}
	b.n++
	if b.drop > 0 && b.n%b.drop == 0 {
		return nil
	}
	b.replies <- r
	return nil
}

func stagedFile(t *testing.T, data []byte) Staged {
	p := filepath.Join(t.TempDir(), "lilguy.bin")
	os.WriteFile(p, data, 0o600)
	h := sha256.Sum256(data)
	return Staged{Part: Part{Name: "lilguy", Path: p, Kind: Firmware}, File: p, SHA256: hex.EncodeToString(h[:])}
}

func TestUpdate_SendFirmwareOverUART(t *testing.T) {
	defer func(w time.Duration) { ReplyWait = w }(ReplyWait)
	ReplyWait = 20 * time.Millisecond
	data := make([]byte, 5000)
	rand.Read(data)
	st := stagedFile(t, data)
	b := &fakeBridge{replies: make(chan OTAReply, 4), drop: 7}
	var pcts []int
	if err := SendFirmware(context.Background(), st, "v0.3.0", b.send, b.replies, func(p int) { pcts = append(pcts, p) }); err != nil {
		t.Fatal(err)
	}
	if !b.booted || !bytes.Equal(b.got.Bytes(), data) {
		t.Fatal("bridge didn't get the whole image")
	}
	if len(pcts) == 0 || pcts[len(pcts)-1] != 100 {
		t.Fatalf("progress %v", pcts)
	}
}

func TestUpdate_SendFirmwareBadSHA(t *testing.T) {
	st := stagedFile(t, []byte("firmware"))
	st.SHA256 = hex.EncodeToString(make([]byte, 32))
	b := &fakeBridge{replies: make(chan OTAReply, 4)}
	if err := SendFirmware(context.Background(), st, "v0.3.0", b.send, b.replies, nil); err == nil || b.booted {
		t.Fatal("booted firmware with the wrong sha")
	}
}
