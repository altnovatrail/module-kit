package module

import (
	"fmt"
	"strconv"

	"github.com/altnovatrail/spec/types/formatv0"
)

// The rules of a reading list.
const (
	RuleReadingListKnownSkills = "reading-list.known-skills"
	RuleReadingListUniqueBooks = "reading-list.unique-books"
)

// uniqueBooks checks reading-list.unique-books: no two books have the same title and the same
// author, each compared as written, letter case and all. A book is told of at the later place, with
// the earlier one it repeats.
func (c *checker) uniqueBooks(path string, list formatv0.ReadingList) {
	type book struct{ title, author formatv0.BookLine }
	first := map[book]int{}
	for i, b := range list.Books {
		key := book{b.Title, b.Author}
		if j, ok := first[key]; ok {
			c.add(RuleReadingListUniqueBooks, path, 0, 0, at("books", strconv.Itoa(i)),
				fmt.Sprintf("the book %s by %s is the book at #/books/%d too: a book that serves several skills and areas names them all once", b.Title, b.Author, j))
			continue
		}
		first[key] = i
	}
}

// readingListSkills checks reading-list.known-skills: every skill that a book names is a skill of
// the module's skill graph.
func (c *checker) readingListSkills(p parts) {
	if p.readingList == nil {
		return
	}
	for i, b := range p.readingList.Books {
		for k, skill := range b.Skills {
			if message, unknown := unknownSkill(p.skillGraph, "the book names", skill); unknown {
				c.add(RuleReadingListKnownSkills, readingListPath, 0, 0, at("books", strconv.Itoa(i), "skills", strconv.Itoa(k)), message)
			}
		}
	}
}
