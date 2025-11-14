
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/draw"
	"image/png"
	"io"
	"log"
	"net/http"
)

const MAGIC = "STEG" // 4 bytes magic

func main() {
	http.Handle("/", http.FileServer(http.Dir("./static")))
	http.HandleFunc("/embed", embedHandler)
	log.Println("Server starting on :8080")
	log.Fatal(http.ListenAndServe(":8080", nil))
}

func embedHandler(w http.ResponseWriter, r *http.Request) {
	err := r.ParseMultipartForm(20 << 20)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	file, _, err := r.FormFile("image")
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	defer file.Close()
	payload := r.FormValue("text")
	img, _, err := image.Decode(file)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}

	// create original data URL
	origBuf := new(bytes.Buffer)
	png.Encode(origBuf, img)
	origDataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(origBuf.Bytes())

	// embed
	stego, err := EmbedLSB(img, []byte(payload))
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	stegoBuf := new(bytes.Buffer)
	png.Encode(stegoBuf, stego)
	stegoDataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(stegoBuf.Bytes())

	resp := map[string]string{
		"original": origDataURL,
		"stego":    stegoDataURL,
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// Convert image to RGBA for easy manipulation
func toRGBA(img image.Image) *image.RGBA {
	b := img.Bounds()
	rgba := image.NewRGBA(b)
	draw.Draw(rgba, b, img, b.Min, draw.Src)
	return rgba
}

// EmbedLSB embeds data with header [MAGIC(4)] + [length(4)] + payload
func EmbedLSB(img image.Image, payload []byte) (image.Image, error) {
	rgba := toRGBA(img)
	bounds := rgba.Bounds()
	totalPixels := (bounds.Dx() * bounds.Dy())
	// we use 3 bits per pixel (R,G,B)
	capacityBits := totalPixels * 3

	header := make([]byte, 8+len(payload))
	copy(header[0:4], []byte(MAGIC))
	binary.BigEndian.PutUint32(header[4:8], uint32(len(payload)))
	copy(header[8:], payload)

	requiredBits := len(header) * 8
	if requiredBits > capacityBits {
		return nil, io.ErrShortBuffer
	}

	bitIdx := 0
	writeBit := func(bit byte) {
		x := bitIdx / 3         // pixel index
		channel := bitIdx % 3   // 0->R,1->G,2->B
		px := x % bounds.Dx()
		py := x / bounds.Dx()
		i := rgba.PixOffset(px+bounds.Min.X, py+bounds.Min.Y)
		orig := rgba.Pix[i+channel]
		orig &= 0xFE            // zero LSB
		orig |= bit             // set LSB
		rgba.Pix[i+channel] = orig
		bitIdx++
	}

	for _, b := range header {
		for i := 7; i >= 0; i-- {
			bit := byte((b >> uint(i)) & 1)
			writeBit(bit)
		}
	}
	return rgba, nil
}

// Optional: Extract function in Go (not used by server itself, but useful for tests)
func ExtractLSB(img image.Image) ([]byte, bool) {
	rgba := toRGBA(img)
	bounds := rgba.Bounds()
	totalPixels := (bounds.Dx() * bounds.Dy())
	capacityBits := totalPixels * 3

	// read first 8 bytes (64 bits) header -> we only need first 8 bytes to get magic and length
	readBits := func(n int) []byte {
		out := make([]byte, n)
		for i := 0; i < n; i++ {
			byteVal := byte(0)
			for j := 0; j < 8; j++ {
				idx := (i*8 + j)
				if idx >= capacityBits {
					return out[:i] // truncated
				}
				pixelIndex := idx / 3
				channel := idx % 3
				px := pixelIndex % bounds.Dx()
				py := pixelIndex / bounds.Dx()
				iOff := rgba.PixOffset(px+bounds.Min.X, py+bounds.Min.Y)
				bit := rgba.Pix[iOff+channel] & 1
				byteVal = (byteVal << 1) | bit
			}
			out[i] = byteVal
		}
		return out
	}

	head := readBits(8) // first 8 bytes
	if len(head) < 8 {
		return nil, false
	}
	if string(head[0:4]) != MAGIC {
		return nil, false
	}
	length := binary.BigEndian.Uint32(head[4:8])
	totalNeededBits := int(8+length) * 8
	if totalNeededBits > capacityBits {
		return nil, false
	}
	data := readBits(int(8 + length))
	return data[8:], true
}
