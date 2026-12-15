package pdf

import _ "embed"

//go:embed assets/NotoSerifJP-Bold.ttf
var notoSerifJPBoldTTF []byte

//go:embed assets/OFL.txt
var oflLicenseText string

// TTFBytes returns the embedded NotoSerifJP-Bold.ttf bytes.
func TTFBytes() []byte {
	return notoSerifJPBoldTTF
}

// LicenseText returns the embedded SIL OFL-1.1 license notice.
func LicenseText() string {
	return oflLicenseText
}
