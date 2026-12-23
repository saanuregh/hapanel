package assets

import _ "embed"

//go:embed fonts/Inter-Regular.ttf
var InterRegularTTF []byte

//go:embed fonts/Inter-Medium.ttf
var InterMediumTTF []byte

//go:embed fonts/Inter-SemiBold.ttf
var InterSemiBoldTTF []byte

//go:embed fonts/Inter-Bold.ttf
var InterBoldTTF []byte

// InterFonts holds the static Inter weight instances (400, 500, 600, 700)
// subsetted to Latin + UI punctuation/symbols with tabular figures preserved.
var InterFonts = [][]byte{
	InterRegularTTF,
	InterMediumTTF,
	InterSemiBoldTTF,
	InterBoldTTF,
}

//go:embed fonts/MaterialDesignIcons.ttf
var IconsTTF []byte

//go:embed icons.txt
var IconsTxt string
