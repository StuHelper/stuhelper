package reviews

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/academic"
)

var (
	ErrInvalid   = errors.New("invalid review input")
	ErrConflict  = errors.New("stale review")
	ErrForbidden = errors.New("review access denied")
)

type Ratings struct {
	Recommendation int `json:"recommendation" minimum:"1" maximum:"5"`
	Quality        int `json:"quality" minimum:"1" maximum:"5"`
	Difficulty     int `json:"difficulty" minimum:"1" maximum:"5"`
	Workload       int `json:"workload" minimum:"1" maximum:"5"`
	Grading        int `json:"grading" minimum:"1" maximum:"5"`
}

func (r Ratings) values() [5]int {
	return [5]int{r.Recommendation, r.Quality, r.Difficulty, r.Workload, r.Grading}
}

type Grade struct {
	Scale string `json:"scale" enum:"percent,five_level,two_level,withdrawn"`
	Value any    `json:"value,omitempty" doc:"Integer 0–100 for percent, pass or fail for two_level, also excellent, good or medium for five_level. Omit for withdrawn."`
}

func (g *Grade) valid() bool {
	if g == nil {
		return true
	}
	switch g.Scale {
	case "percent":
		n, ok := g.Value.(float64)
		return ok && math.Trunc(n) == n && n >= 0 && n <= 100
	case "five_level", "two_level":
		s, ok := g.Value.(string)
		return ok && (s == "pass" || s == "fail" || g.Scale == "five_level" && (s == "excellent" || s == "good" || s == "medium"))
	case "withdrawn":
		return g.Value == nil
	}
	return false
}

type ReviewContent struct {
	Title            string            `json:"title,omitempty" maxLength:"200"`
	Body             string            `json:"body" minLength:"1" maxLength:"20000"`
	Signed           bool              `json:"signed,omitempty"`
	Ratings          *Ratings          `json:"ratings,omitempty"`
	Grade            *Grade            `json:"grade,omitempty"`
	AssessmentMethod string            `json:"assessment_method,omitempty" enum:"closed_book,open_book,project_or_paper,presentation,mixed"`
	Disclosures      []DisclosureField `json:"disclosures,omitempty" maxItems:"5" nullable:"false"`
}

type DisclosureField string

const (
	DisclosureName         DisclosureField = "real_name"
	DisclosureDepartment   DisclosureField = "department"
	DisclosureGender       DisclosureField = "gender"
	DisclosureBadge        DisclosureField = "teacher"
	DisclosureOrganization DisclosureField = "organization"
)

var disclosureKeys = []DisclosureField{DisclosureName, DisclosureDepartment, DisclosureGender, DisclosureBadge, DisclosureOrganization}

func validDisclosures(items []DisclosureField) bool {
	for i, key := range items {
		if !slices.Contains(disclosureKeys, key) || slices.Contains(items[:i], key) {
			return false
		}
	}
	return true
}

func validAssessment(method string) bool {
	switch method {
	case "", "closed_book", "open_book", "project_or_paper", "presentation", "mixed":
		return true
	}
	return false
}

func (c ReviewContent) valid(kind string) bool {
	if strings.TrimSpace(c.Body) == "" || !c.Grade.valid() || !validDisclosures(c.Disclosures) || !validAssessment(c.AssessmentMethod) {
		return false
	}
	if kind != "course" {
		return (kind == "mentor" || kind == "reply" && c.Title == "" && len(c.Disclosures) == 0) && c.Ratings == nil && c.Grade == nil && c.AssessmentMethod == ""
	}
	if c.Ratings == nil {
		return false
	}
	for _, v := range c.Ratings.values() {
		if v < 1 || v > 5 {
			return false
		}
	}
	return true
}

type NewReview struct {
	Kind             string   `json:"kind" enum:"course,mentor"`
	TargetKind       string   `json:"target_kind" enum:"course,teacher"`
	TargetID         string   `json:"target_id" format:"uuid"`
	TermID           string   `json:"term_id,omitempty" format:"uuid"`
	TeacherIDs       []string `json:"teacher_ids,omitempty" maxItems:"50" nullable:"false"`
	EnrollmentStatus string   `json:"enrollment_status,omitempty" enum:"enrolled,not_enrolled,unknown"`
	ReviewContent
}
type ReviewReply struct {
	Body         string `json:"body" minLength:"1" maxLength:"20000"`
	Signed       bool   `json:"signed,omitempty"`
	TeacherReply bool   `json:"teacher_reply,omitempty"`
	ParentID     string `json:"parent_id,omitempty" format:"uuid"`
}
type EditReview struct {
	ClearGrade       bool               `json:"clear_grade,omitempty"`
	ClearAssessment  bool               `json:"clear_assessment,omitempty"`
	Title            *string            `json:"title,omitempty" maxLength:"200"`
	Body             *string            `json:"body,omitempty" minLength:"1" maxLength:"20000"`
	Signed           *bool              `json:"signed,omitempty"`
	Ratings          *Ratings           `json:"ratings,omitempty"`
	Grade            *Grade             `json:"grade,omitempty"`
	AssessmentMethod *string            `json:"assessment_method,omitempty" enum:"closed_book,open_book,project_or_paper,presentation,mixed"`
	Disclosures      *[]DisclosureField `json:"disclosures,omitempty" maxItems:"5" nullable:"false"`
}

type PublicAuthor struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	AvatarURL   string `json:"avatar_url"`
}
type ReviewAppend struct {
	ID        string    `json:"id" format:"uuid"`
	Body      string    `json:"body"`
	State     string    `json:"state" enum:"pending,published,removed"`
	CreatedAt time.Time `json:"created_at"`
}
type ThreadAuthor struct {
	IsAnonymous    bool   `json:"is_anonymous"`
	IsRootAuthor   bool   `json:"is_root_author"`
	AnonymousSeq   *int   `json:"anonymous_seq,omitempty"`
	AnonymousLabel string `json:"anonymous_label,omitempty"`
}
type ParentAuthor struct {
	ThreadAuthor
	DisplayName string `json:"display_name,omitempty"`
}
type Review struct {
	ThreadAuthor
	ParentAuthor          *ParentAuthor     `json:"parent_author,omitempty"`
	ReaderMark            string            `json:"reader_mark,omitempty"`
	CanAppeal             bool              `json:"can_appeal"`
	CanRepublish          bool              `json:"can_republish"`
	TargetShortCode       string            `json:"target_short_code"`
	TargetName            string            `json:"target_name"`
	TermName              string            `json:"term_name"`
	TeacherNames          []string          `json:"teacher_names" nullable:"false"`
	RootShortCode         string            `json:"root_short_code,omitempty"`
	MyVote                int16             `json:"my_vote"`
	EditUntil             *time.Time        `json:"edit_until,omitempty"`
	ID                    string            `json:"id" format:"uuid"`
	ShortCode             string            `json:"short_code" pattern:"^[1-9][0-9]{9}$"`
	School                string            `json:"school"`
	SchoolID              string            `json:"school_id" format:"uuid"`
	Campus                string            `json:"campus"`
	CampusID              string            `json:"campus_id,omitempty" format:"uuid"`
	Kind                  string            `json:"kind" enum:"course,mentor,reply"`
	TargetKind            string            `json:"target_kind" enum:"course,teacher"`
	TargetID              string            `json:"target_id" format:"uuid"`
	RootID                string            `json:"root_id,omitempty" format:"uuid"`
	ParentID              string            `json:"parent_id,omitempty" format:"uuid"`
	TermID                string            `json:"term_id,omitempty" format:"uuid"`
	TeacherIDs            []string          `json:"teacher_ids" nullable:"false"`
	Signed                bool              `json:"signed"`
	TeacherReply          bool              `json:"teacher_reply"`
	TeacherID             string            `json:"teacher_id,omitempty" format:"uuid"`
	TeacherName           string            `json:"teacher_name,omitempty"`
	TeacherDepartment     string            `json:"teacher_department,omitempty"`
	TeacherGender         string            `json:"teacher_gender,omitempty"`
	ShowTeacherBadge      bool              `json:"show_teacher_badge"`
	CanTeacherReply       bool              `json:"can_teacher_reply"`
	LowScoreFoldThreshold int               `json:"low_score_fold_threshold"`
	Folded                bool              `json:"folded"`
	EnrollmentStatus      string            `json:"enrollment_status,omitempty" enum:"enrolled,not_enrolled,unknown"`
	EnrollmentVerified    bool              `json:"enrollment_verified"`
	Author                *PublicAuthor     `json:"author,omitempty"`
	Mine                  bool              `json:"mine"`
	Title                 string            `json:"title"`
	Body                  string            `json:"body"`
	Ratings               *Ratings          `json:"ratings,omitempty"`
	Grade                 *Grade            `json:"grade,omitempty"`
	AssessmentMethod      string            `json:"assessment_method,omitempty" enum:"closed_book,open_book,project_or_paper,presentation,mixed"`
	Disclosures           []DisclosureField `json:"disclosures" nullable:"false"`
	Appends               []ReviewAppend    `json:"appends" nullable:"false"`
	State                 string            `json:"state" enum:"published,pending,flagged,hidden,removed,withdrawn,deleted"`
	Featured              bool              `json:"featured"`
	ReasonCode            string            `json:"moderation_reason_code"`
	Upvotes               int32             `json:"upvotes"`
	Downvotes             int32             `json:"downvotes"`
	ReplyCount            int32             `json:"reply_count"`
	Revision              int32             `json:"revision"`
	CreatedAt             time.Time         `json:"created_at"`
	UpdatedAt             time.Time         `json:"updated_at"`
	PublishedAt           *time.Time        `json:"published_at,omitempty"`
}

// Unsigned posts omit author. A signed post whose author is unavailable
// carries explicit null, including when embedded in a thread.
type reviewFields Review

func (r Review) MarshalJSON() ([]byte, error) {
	return r.marshal(nil, "")
}

func (r Review) marshal(replies *[]Review, next string) ([]byte, error) {
	var author **PublicAuthor
	if r.Signed {
		author = &r.Author
	}
	return json.Marshal(struct {
		reviewFields
		Author  **PublicAuthor `json:"author,omitempty"`
		Replies *[]Review      `json:"replies,omitempty"`
		Next    string         `json:"replies_next_cursor,omitempty"`
	}{reviewFields(r), author, replies, next})
}

func (r ReviewDetail) MarshalJSON() ([]byte, error) {
	return r.marshal(&r.Replies, r.RepliesNextCursor)
}

type ReviewDetail struct {
	RepliesNextCursor string `json:"replies_next_cursor,omitempty"`
	Review
	Replies []Review `json:"replies" nullable:"false"`
}
type ReviewPage struct {
	LowScoreFoldThreshold int      `json:"low_score_fold_threshold,omitempty"`
	Items                 []Review `json:"items" nullable:"false"`
	NextCursor            string   `json:"next_cursor"`
}
type ReviewTeacher struct {
	ID        string `json:"id" format:"uuid"`
	Name      string `json:"name"`
	ShortCode string `json:"short_code"`
}
type Composer struct {
	TeacherReplySignature string              `json:"teacher_reply_signature,omitempty"`
	TermTeacherIDs        map[string][]string `json:"term_teacher_ids"`
	Eligible              bool                `json:"eligible"`
	TargetID              string              `json:"target_id" format:"uuid"`
	Terms                 []academic.Term     `json:"terms" nullable:"false"`
	Teachers              []ReviewTeacher     `json:"teachers" nullable:"false"`
	DraftIDs              []string            `json:"draft_ids" nullable:"false"`
	EntryIDs              []string            `json:"entry_ids" nullable:"false"`
	EnrolledTermID        string              `json:"enrolled_term_id,omitempty" format:"uuid"`
	EnrolledTeacherIDs    []string            `json:"enrolled_teacher_ids" nullable:"false"`
	EnrollmentStatus      string              `json:"enrollment_status,omitempty" enum:"enrolled,not_enrolled,unknown"`
	EnrollmentVerified    bool                `json:"enrollment_verified"`
	EnrollmentSyncActive  bool                `json:"enrollment_sync_active"`
}

func decode[T any](data []byte, err error) (T, error) {
	var v T
	if err == nil {
		err = json.Unmarshal(data, &v)
	}
	return v, err
}
