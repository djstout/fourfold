package assets

import _ "embed"

// IBM Plex, by Mike Abbink and Bold Monday for IBM, under the SIL Open Font License 1.1 (fonts/LICENSE.txt).

//go:embed fonts/IBMPlexSans-Regular.ttf
var SansRegular []byte

//go:embed fonts/IBMPlexSans-Medium.ttf
var SansMedium []byte

//go:embed fonts/IBMPlexSans-SemiBold.ttf
var SansSemiBold []byte

//go:embed fonts/IBMPlexMono-Regular.ttf
var MonoRegular []byte
