package catalog

import "time"

type Record struct {
	ID        string    `json:"id" format:"uuid"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type School struct {
	Record
	Revision    int64  `json:"revision"`
	Slug        string `json:"slug"`
	Code        string `json:"code"`
	ShortName   string `json:"short_name"`
	EnglishName string `json:"english_name"`
	Description string `json:"description"`
}

type Campus struct {
	Record
	Revision  int64  `json:"revision"`
	Slug      string `json:"slug"`
	ShortName string `json:"short_name"`
}

type Department struct {
	Record
	Revision int64  `json:"revision"`
	Code     string `json:"code"`
}

type Taxonomy struct {
	LocalizedNames   map[string]string `json:"localized_names,omitempty"`
	FilterHidden     bool              `json:"filter_hidden,omitempty"`
	FilterCategoryID string            `json:"filter_category_id,omitempty"`
	Record
	Revision  int64 `json:"revision"`
	SortOrder int32 `json:"sort_order"`
}

type SchoolSummary struct {
	School
	MyScheduleEnabled bool     `json:"my_schedule_enabled"`
	Campuses          []Campus `json:"campuses" nullable:"false"`
}

type Structure struct {
	SchoolSummary
	Departments []Department `json:"departments" nullable:"false"`
	Categories  []Taxonomy   `json:"categories" nullable:"false"`
	Natures     []Taxonomy   `json:"natures" nullable:"false"`
}

type Entry struct {
	Record
	Revision     int64    `json:"revision"`
	ShortCode    string   `json:"short_code" pattern:"^[1-9][0-9]{9}$"`
	CampusID     *string  `json:"campus_id" format:"uuid" nullable:"true"`
	DepartmentID *string  `json:"department_id" format:"uuid" nullable:"true"`
	CanonicalID  *string  `json:"canonical_id" format:"uuid" nullable:"true"`
	Aliases      []string `json:"aliases" nullable:"false"`
}

type Course struct {
	LocalizedNames map[string]string `json:"localized_names,omitempty"`
	CourseKind     string            `json:"course_kind,omitempty"`
	Entry
	CategoryID  *string  `json:"category_id" format:"uuid" nullable:"true"`
	NatureID    *string  `json:"nature_id" format:"uuid" nullable:"true"`
	CourseCode  string   `json:"course_code"`
	EnglishName string   `json:"english_name"`
	Credits     *float64 `json:"credits" nullable:"true"`
	Hours       *float64 `json:"hours" nullable:"true"`
	Description string   `json:"description"`
	FormerCodes []string `json:"former_codes" nullable:"false"`
	FormerNames []string `json:"former_names" nullable:"false"`
}

type NamedRef struct {
	LocalizedNames   map[string]string `json:"localized_names,omitempty"`
	FilterHidden     bool              `json:"filter_hidden,omitempty"`
	FilterCategoryID string            `json:"filter_category_id,omitempty"`
	ID               string            `json:"id" format:"uuid"`
	Name             string            `json:"name"`
}

type CampusRef struct {
	ID   string `json:"id" format:"uuid"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type TeacherRef struct {
	ID        string `json:"id" format:"uuid"`
	ShortCode string `json:"short_code" pattern:"^[1-9][0-9]{9}$"`
	Name      string `json:"name"`
	Title     string `json:"title,omitempty"`
}

type CourseItem struct {
	ReviewCount    int64  `json:"review_count"`
	Recommendation string `json:"recommendation" enum:"unrated,not_recommended,average,recommended,strongly_recommended"`

	Course
	TeacherIDs []string     `json:"teacher_ids" nullable:"false"`
	Teachers   []TeacherRef `json:"teachers" nullable:"false"`
}

type Teacher struct {
	Entry
	Title       string `json:"title"`
	Bio         string `json:"bio"`
	AvatarURL   string `json:"avatar_url"`
	HomepageURL string `json:"homepage_url"`
}

type TeacherItem struct {
	ReviewCount    int64  `json:"review_count"`
	Recommendation string `json:"recommendation" enum:"unrated,not_recommended,average,recommended,strongly_recommended"`

	Teacher
	CourseCount      int64  `json:"course_count"`
	HomepagePhotoURL string `json:"homepage_photo_url,omitempty"`
}

type CourseDetail struct {
	School         School     `json:"school"`
	Course         Course     `json:"course"`
	Campus         *CampusRef `json:"campus,omitempty"`
	Department     *NamedRef  `json:"department,omitempty"`
	Category       *NamedRef  `json:"category,omitempty"`
	Nature         *NamedRef  `json:"nature,omitempty"`
	Teachers       []Teacher  `json:"teachers" nullable:"false"`
	RedirectedFrom string     `json:"redirected_from,omitempty"`
}

type TeacherDetail struct {
	School         School     `json:"school"`
	Teacher        Teacher    `json:"teacher"`
	Campus         *CampusRef `json:"campus,omitempty"`
	Department     *NamedRef  `json:"department,omitempty"`
	Courses        []Course   `json:"courses" nullable:"false"`
	RedirectedFrom string     `json:"redirected_from,omitempty"`
}

type Facet struct {
	LocalizedNames map[string]string `json:"localized_names,omitempty"`
	ID             string            `json:"id" format:"uuid"`
	Slug           string            `json:"slug,omitempty"`
	Name           string            `json:"name"`
	Count          int64             `json:"count"`
}

type TeacherFacets struct {
	Campuses    []Facet `json:"campuses" nullable:"false"`
	Departments []Facet `json:"departments" nullable:"false"`
}

type CourseFacets struct {
	TeacherFacets
	Categories []Facet `json:"categories" nullable:"false"`
	Natures    []Facet `json:"natures" nullable:"false"`
}

type CoursesPage struct {
	Items      []CourseItem `json:"items" nullable:"false"`
	Total      int64        `json:"total"`
	NextCursor string       `json:"next_cursor"`
	Facets     CourseFacets `json:"facets"`
}

type TeachersPage struct {
	Items      []TeacherItem `json:"items" nullable:"false"`
	Total      int64         `json:"total"`
	NextCursor string        `json:"next_cursor"`
	Facets     TeacherFacets `json:"facets"`
}

type SearchHit struct {
	Kind       string   `json:"kind" enum:"school,course,teacher,resource,post,review,wiki"`
	School     string   `json:"school"`
	ID         string   `json:"id" format:"uuid"`
	Name       string   `json:"name"`
	Title      string   `json:"title,omitempty"`
	ShortCode  string   `json:"short_code,omitempty"`
	Code       string   `json:"code,omitempty"`
	Credits    *float64 `json:"credits,omitempty"`
	Department string   `json:"department,omitempty"`
	CategoryID string   `json:"category_id,omitempty"`
	Category   string   `json:"category,omitempty"`
}

type SearchPage struct {
	Items      []SearchHit `json:"items" nullable:"false"`
	NextCursor string      `json:"next_cursor"`
}
