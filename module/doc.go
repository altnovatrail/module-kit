// Package module reads an author's module and checks it as the module format says: its layout and
// the format version it names, each file by the YAML rules and against the schema of its part, and
// the format rules within each part, between parts and of the whole module — the tiers of the skill
// graph, the templates with every instance and solver, the leak check of the texts a learner sees
// before solving, the page of a workbook, and the translations, each language whole and every rule
// of the parts held on the module in that language. A breach names the ID of its rule and its
// place, and a warning of a report refuses nothing. The CLI's check and build call it, and
// module-registry from stage 4.
//
// Check runs the solvers of a module's templates one on each CPU, with the caller's context, and
// CheckModule gives the numbers of their instances to the build of a package, so that each solver
// runs once.
//
// SkillAreas gives the area of each skill, its own or the fallback area of the module's subject, by
// the package's copy of the format's areas.yaml, byte for byte that of spec.Format at the tag go.mod
// requires: the build of a package writes them as skill_areas.
package module
