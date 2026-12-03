package main

import _ "embed"

// IBM Plex, by Mike Abbink and Bold Monday for IBM, under the SIL Open Font License 1.1 (fonts/LICENSE.txt).

//go:embed fonts/IBMPlexSans-Regular.ttf
var fontSans []byte

//go:embed fonts/IBMPlexSans-Medium.ttf
var fontSansMedium []byte

//go:embed fonts/IBMPlexSans-SemiBold.ttf
var fontSansSemiBold []byte

//go:embed fonts/IBMPlexMono-Regular.ttf
var fontMono []byte
