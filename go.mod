module rove

go 1.27.3

require (
	github.com/ebitengine/purego v0.11.1
	// v0.10.0 plus mygo #2374, which frees the text systems of ended
	// Testers. v0.10.0 lacks it, and our UI tests then grow past 5 GB.
	// Move to a release once one includes it.
	github.com/egoist/mygo v0.10.1-0.20261126041718-a8dd9d257f1f
	golang.org/x/image v0.46.0
)

require (
	github.com/ProtonMail/go-crypto v1.4.1 // indirect
	github.com/cloudflare/circl v1.6.2 // indirect
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/klauspost/compress v1.18.6 // indirect
	github.com/ulikunitz/xz v0.5.15 // indirect
	go.digitalxero.dev/rpm v0.3.4 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	golang.org/x/net v0.59.0 // indirect
	golang.org/x/sys v0.48.0 // indirect
	golang.org/x/text v0.43.0 // indirect
)

tool github.com/egoist/mygo/cmd/mygo
