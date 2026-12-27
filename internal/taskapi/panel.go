package taskapi

import _ "embed"

//go:embed panel.html
var page string

//go:embed panel.js
var panelScript string

//go:embed workspace.js
var evidenceScript string

var script = evidenceScript + "\n;" + panelScript

//go:embed panel.css
var style string
