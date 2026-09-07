package helpers

import "strings"

// GetSubjectsForClass returns the subjects assigned to a supported class.
func GetSubjectsForClass(class string) []string {
	jssSubjects := []string{
		"English Language", "Mathematics", "P.H.E", "Computer Studies", "Business Studies",
		"Basic Science", "Agricultural Science", "C.C.A", "Social Studies", "C.R.S",
		"Home Economics", "Security Education", "Civic Education", "Basic Technology", "History",
	}
	ss1Subjects := []string{
		"English Language", "Mathematics", "Civic Education", "Marketing", "Government",
		"Economics", "Geography", "Commerce", "Chemistry", "C.R.S", "Biology",
		"Agricultural Science", "Computer Studies", "Physics", "Literature",
	}
	ss2ASubjects := []string{
		"English Language", "Mathematics", "Chemistry", "Physics", "Civic Education",
		"Biology", "Geography", "Agricultural Science", "Computer Studies",
	}
	ss2BSubjects := []string{
		"English Language", "Mathematics", "Civic Education", "Government", "Biology",
		"Literature", "Commerce", "C.R.S", "Geography", "Computer Science",
	}
	ss2CSubjects := []string{
		"English Language", "Mathematics", "Civic Education", "Biology", "Economics",
		"Marketing", "Government", "Geography", "Computer Science", "Commerce",
	}

	switch strings.ToUpper(strings.TrimSpace(class)) {
	case "JSS 1", "JSS1", "JSS 2A", "JSS2A", "JSS 2B", "JSS2B", "JSS 3A", "JSS3A", "JSS 3B", "JSS3B":
		return jssSubjects
	case "SS 1A", "SS1A", "SS 1B", "SS1B":
		return ss1Subjects
	case "SS 2A", "SS2A":
		return ss2ASubjects
	case "SS 2B", "SS2B":
		return ss2BSubjects
	case "SS 2C", "SS2C":
		return ss2CSubjects
	default:
		return jssSubjects
	}
}
