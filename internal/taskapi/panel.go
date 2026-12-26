package taskapi

import _ "embed"

//go:embed panel.html
var page string

//go:embed panel.js
var script string

//go:embed panel.css
var style string
