

// #Package is what a Boldly Terminal package says about itself, in package.cue.
#Package: {
	name:     =~"^[a-z][a-z0-9-]*$"
	version:  =~"^[0-9]+\\.[0-9]+\\.[0-9]+"
	summary:  string & !=""
	// source: where it is built from, pinned (a crate and version, a tag, a hash).
	source:   string & !=""
	licence:  string & !=""
	// commands: the names you type, each run by one .wasm file in the folder.
	commands: [=~"^[a-z][a-z0-9._-]*$"]: =~"\\.wasm$"
	// download: where a .wasm that doesn't come with Terminal is fetched from.
	// The file must match the hash the build recorded, so the host isn't trusted.
	download?: [=~"\\.wasm$"]: =~"^https://"
	// env: set for every run, like PYTHON_BASIC_REPL: "1".
	env?: [=~"^[A-Z_][A-Z0-9_]*$"]: string
	// cant: what it can't do, in plain words, shown by pkg.
	cant?: [...string]
	may: {
		// files: "." the folder you're in, "~" your home, "phone" shared storage.
		files: [ "." | "~" | "phone"]: "read" | "write"
		// net: hosts it may reach. Nothing yet: packages have no network.
		net: [...string] & []
	}
}
