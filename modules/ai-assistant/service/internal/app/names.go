package app

import "slices"

// matchPerson finds who the model meant by said: a username, full name or
// first name, as whole words, and only words the admin really typed (in
// question). Several usernames mean the admin has to say which.
func matchPerson(users []user, said, question string) []string {
	words, typed := wordsOf(said), wordsOf(question)
	within := func(part, all []string) bool {
		return len(part) > 0 && !slices.ContainsFunc(part, func(w string) bool { return !slices.Contains(all, w) })
	}
	if !within(words, typed) {
		return nil
	}
	var found, inFull []string
	for _, u := range users {
		full := wordsOf(u.Name)
		if slices.Equal(words, wordsOf(u.Username)) || slices.Equal(words, full) || len(full) > 0 && slices.Equal(words, full[:1]) {
			found = append(found, u.Username)
			if len(full) > 1 && within(full, typed) {
				inFull = append(inFull, u.Username)
			}
		}
	}
	// "Sara Karimi" was typed even if the model kept only "Sara".
	if len(found) > 1 && len(inFull) > 0 {
		return inFull
	}
	return found
}
