// Package frame builds dash-mod v1 frames (one JSON object, at most 240
// bytes) for DASH and S.C.R.E.E.N.
package frame

import (
	"encoding/json"
	"fmt"
)

// Max is the dash-mod v1 size limit.
const Max = 240

// Encode marshals v and fails if the result is over Max bytes.
func Encode(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	if len(b) > Max {
		return "", fmt.Errorf("frame: %d bytes, over %d", len(b), Max)
	}
	return string(b), nil
}
