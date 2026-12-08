package module

import (
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/altnovatrail/spec/types/formatv0"
)

// The IDs of the rules of the class catalog, of the classes and techniques that tasks and lessons
// name, and of the pictures of the technique catalog and the memo.
const (
	RuleClassesKnownTechniques    = "classes.known-techniques"
	RuleClassesKnownTraps         = "classes.known-traps"
	RuleTaskKnownClass            = "task.known-class"
	RuleLessonKnownClass          = "lesson.known-class"
	RuleLessonKnownTechnique      = "lesson.known-technique"
	RuleTechniquesKnownPictures   = "techniques.known-pictures"
	RuleMemoKnownPictures         = "memo.known-pictures"
	techniqueCatalog, trapCatalog = "technique catalog", "trap catalog"
)

// classTools checks classes.known-techniques and classes.known-traps: every technique and every trap
// that a class names is one of the module's technique catalog and trap catalog.
func (c *checker) classTools(p parts) {
	if p.classes == nil {
		return
	}
	for _, id := range slices.Sorted(maps.Keys(p.classes.Classes)) {
		class := p.classes.Classes[id]
		for k, technique := range class.Techniques {
			if message, unknown := unknownEntry(p.techniques, "the class names the technique", string(technique), techniqueCatalog); unknown {
				c.add(RuleClassesKnownTechniques, classesPath, 0, 0, at("classes", string(id), "techniques", strconv.Itoa(k)), message)
			}
		}
		for k, trap := range class.Traps {
			if message, unknown := unknownEntry(p.traps, "the class names the trap", string(trap), trapCatalog); unknown {
				c.add(RuleClassesKnownTraps, classesPath, 0, 0, at("classes", string(id), "traps", strconv.Itoa(k)), message)
			}
		}
	}
}

// A catalog of the module whose entries a part names by local ID.
type catalog interface {
	*formatv0.Techniques | *formatv0.Traps | *formatv0.Classes
}

// unknownEntry says whether an entry that a part names is missing from a catalog of the module,
// which the module may not have, with the message of the breach: what names it, then why.
func unknownEntry[C catalog](in C, names, id, what string) (string, bool) {
	var has bool
	switch in := any(in).(type) {
	case *formatv0.Techniques:
		if in == nil {
			return fmt.Sprintf("%s %s, and the module has no %s", names, id, what), true
		}
		has = hasKey(in.Techniques, formatv0.TechniqueID(id))
	case *formatv0.Traps:
		if in == nil {
			return fmt.Sprintf("%s %s, and the module has no %s", names, id, what), true
		}
		has = hasKey(in.Traps, formatv0.TrapID(id))
	case *formatv0.Classes:
		if in == nil {
			return fmt.Sprintf("%s %s, and the module has no %s", names, id, what), true
		}
		has = hasKey(in.Classes, formatv0.ClassID(id))
	}
	if has {
		return "", false
	}
	return fmt.Sprintf("%s %s, which the %s does not have", names, id, what), true
}

// knownClass checks task.known-class: the class of a task is a class of the module's class catalog.
func (c *checker) knownClass(path string, task formatv0.Task, classes *formatv0.Classes) {
	if task.Class == nil {
		return
	}
	if message, unknown := unknownEntry(classes, "the task is of the class", string(*task.Class), "class catalog"); unknown {
		c.add(RuleTaskKnownClass, path, 0, 0, at("class"), message)
	}
}

// lessonCatalogs checks lesson.known-class and lesson.known-technique: the class of a lesson is a
// class of the module's class catalog, and its technique a technique of its technique catalog; and
// the half of lesson.known-pictures that reads the drawing of the adult's card.
func (c *checker) lessonCatalogs(path string, lesson formatv0.Lesson, p parts) {
	if lesson.Class != nil {
		if message, unknown := unknownEntry(p.classes, "the lesson is of the class", string(*lesson.Class), "class catalog"); unknown {
			c.add(RuleLessonKnownClass, path, 0, 0, at("class"), message)
		}
	}
	if lesson.Technique != nil {
		if message, unknown := unknownEntry(p.techniques, "the lesson teaches the technique", string(*lesson.Technique), techniqueCatalog); unknown {
			c.add(RuleLessonKnownTechnique, path, 0, 0, at("technique"), message)
		}
	}
	if adult := lesson.ForAdult; adult != nil && adult.Drawing.Picture != nil {
		c.picture(RuleLessonKnownPictures, path, p.media, *adult.Drawing.Picture, "for_adult", "drawing", "picture", "picture")
	}
}

// catalogPictures checks techniques.known-pictures and memo.known-pictures: the picture of every
// technique, and of every part of the memo, is a file of the module, in media/.
func (c *checker) catalogPictures(p parts) {
	if p.techniques != nil {
		for _, id := range slices.Sorted(maps.Keys(p.techniques.Techniques)) {
			if picture := p.techniques.Techniques[id].Picture; picture != nil {
				c.picture(RuleTechniquesKnownPictures, techniquesPath, p.media, *picture, "techniques", string(id), "picture", "picture")
			}
		}
	}
	if p.memo != nil {
		pictures(c, RuleMemoKnownPictures, memoPath, p.media, p.memo.Parts, "parts")
	}
}

// picture checks that one picture is a file of the module, in media/, by the rule and at the place.
func (c *checker) picture(rule, path string, media map[string]bool, picture formatv0.Picture, place ...string) {
	if !media[mediaFolder+string(picture.Picture)] {
		c.add(rule, path, 0, 0, at(place...), fmt.Sprintf("the picture %s is no file of the module in %s", picture.Picture, mediaFolder))
	}
}
