package skills

import _ "embed"

// PromptbookSkillMD is the bundled agent skill markdown embedded into the binary.
//
//go:embed promptbook/SKILL.md
var PromptbookSkillMD string
