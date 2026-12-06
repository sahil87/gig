package events

import "github.com/sahil87/gig/internal/clis"

// init registers the built-in installers a definition's events.installer.reader
// may name, in one place.
func init() {
	registerInstaller(clis.InstallerNestedJSON, func() installer { return nestedJSON{} })
	registerInstaller(clis.InstallerNamedJSON, func() installer { return namedJSON{} })
	registerInstaller(clis.InstallerHookFile, func() installer { return hookFile{} })
	registerInstaller(clis.InstallerTOMLBlock, func() installer { return tomlBlock{} })
	registerInstaller(clis.InstallerOpenCodePlugin, func() installer { return openCodePlugin{} })
}
