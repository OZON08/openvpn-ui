package lib

import (
	"encoding/base64"
	"html/template"

	"rsc.io/qr"
)

// QRCode returns the text as the address of an image that a page can contain directly.
func QRCode(text string) (template.URL, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return "", err
	}
	code.Scale = 6
	return template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG())), nil
}
