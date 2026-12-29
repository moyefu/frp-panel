package scripts

import "embed"

//go:embed agent-install.sh agent-install.ps1 agent-install.bat
var FS embed.FS
