module github.com/Ryoku-dev/ryostore-attempt-3

go 1.26

require (
	gioui.org v0.10.3
	golang.org/x/image v0.26.0
)

require (
	github.com/godbus/dbus/v5 v5.2.2 // indirect
	golang.org/x/net v0.48.0 // indirect
)

require (
	gioui.org/shader v1.0.9 // indirect
	github.com/BurntSushi/toml v1.6.0
	github.com/go-text/typesetting v0.3.5 // indirect
	github.com/ryoku-dev/ryoku/docs/lithic/library/go v0.0.0
	golang.org/x/exp/shiny v0.0.0-20250408133849-7e4ce0ab07d0
	golang.org/x/sys v0.47.0
	golang.org/x/text v0.32.0 // indirect
)

replace github.com/ryoku-dev/ryoku/docs/lithic/library/go => ./third_party/lithic
