package repository

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"net/http"

	"testing"
)

const productPath = "uploads/product.png"
const recolorPrompt = "Edit the supplied product image. Recolor only the red body of the centered bottle to saturated green. Keep the black cap, white background, proportions and composition. Output a square PNG."

func productPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1024, 1024))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(384, 276, 640, 768), image.NewUniform(color.RGBA{R: 220, G: 30, B: 44, A: 255}), image.Point{}, draw.Src)
	draw.Draw(img, image.Rect(416, 226, 608, 276), image.Black, image.Point{}, draw.Src)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func mockEditImage(t *testing.T, w http.ResponseWriter, r *http.Request) {
	t.Helper()
	file, header, err := r.FormFile("image")
	if err != nil {
		t.Error(err)
		w.WriteHeader(400)
		return
	}
	defer func() { _ = file.Close() }()
	raw, err := io.ReadAll(file)
	if err != nil || header.Header.Get("Content-Type") != "image/png" || r.FormValue("n") != "1" || r.FormValue("size") != "1024x1024" || r.FormValue("response_format") != "b64_json" || r.FormValue("model") != "fixture" {
		t.Error("invalid multipart edit contract", err)
		w.WriteHeader(400)
		return
	}
	if r.FormValue("prompt") == recolorPrompt && !bytes.Equal(raw, productPNG(t)) {
		t.Error("supplier received different product bytes")
		w.WriteHeader(400)
		return
	}
	source, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Error(err)
		w.WriteHeader(400)
		return
	}
	out := image.NewRGBA(image.Rect(0, 0, 1024, 1024))
	for y := range 1024 {
		for x := range 1024 {
			c := source.At(x*source.Bounds().Dx()/1024, y*source.Bounds().Dy()/1024)
			red, g, b, _ := c.RGBA()
			if red > 2*g && red > 2*b {
				c = color.RGBA{R: 22, G: 188, B: 53, A: 255}
			}
			out.Set(x, y, c)
		}
	}
	var encoded bytes.Buffer
	if err = png.Encode(&encoded, out); err != nil {
		t.Error(err)
		return
	}
	if err = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": encoded.Bytes()}}}); err != nil {
		t.Error(err)
	}
}

func verifyRecoloredProduct(t *testing.T, raw []byte) {
	t.Helper()
	img, e := png.Decode(bytes.NewReader(raw))
	if e != nil {
		t.Fatal(e)
	}
	red, g, b, _ := img.At(512, 512).RGBA()
	if g <= red || g <= b {
		t.Fatalf("downloaded product body is not green: RGB %d %d %d", red>>8, g>>8, b>>8)
	}
	for _, p := range []image.Point{{64, 64}, {960, 960}} {
		r, g, b, _ := img.At(p.X, p.Y).RGBA()
		if min(r, g, b) < 0xc000 {
			t.Fatal("background changed", p)
		}
	}
}
