package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"testing"
)

func TestExportValidation(t *testing.T) {
	for _, item := range []struct {
		k, s string
		ok   bool
	}{
		{"html", "<script/>", false},
		{"csv", "path,body\n", false},
		{"csv", "\ufeffdate,client,model,turns\r\n", true},
		{"json", `{"rows":[]}`, true},
		{"json", `{bad json}`, false},
		{"png", "not a PNG", false},
		{"png", "", false},
	} {
		b, e := encoded(item.k, item.s)
		if item.ok != (e == nil) || item.ok && string(b) != item.s {
			t.Errorf("validation failed for %s", item.k)
		}
	}
	for _, w := range []int{32, 1080} {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, 1440))); err != nil {
			t.Fatal(err)
		}
		raw, err := encoded("png", base64.StdEncoding.EncodeToString(buf.Bytes()))
		if (err == nil) != (w == 1080) || err == nil && !bytes.Equal(raw, buf.Bytes()) {
			t.Fatalf("PNG validation at width %d", w)
		}
	}
}
