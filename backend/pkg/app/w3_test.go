package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
)

func TestW3ReviewIdentitiesAndMeans(t *testing.T) {
	f := reviewClients(t)
	ctx := t.Context()
	root := f.post()
	if !root.IsRootAuthor || !root.IsAnonymous || root.AnonymousSeq == nil || *root.AnonymousSeq != 0 || root.Author != nil {
		t.Fatal(root.ThreadAuthor)
	}
	f.exec(`INSERT INTO identity.users(username,display_name) SELECT 'participant_'||i,'Participant' FROM generate_series(1,100) i`)
	errors := make(chan error, 12)
	for n := 1; n <= 12; n++ {
		go func() {
			_, err := f.owner.Exec(ctx, `INSERT INTO core.reviews(short_code,school_id,kind,target_kind,target_id,root_id,parent_id,author_id,state,body)
 SELECT $1,r.school_id,'reply',r.target_kind,r.target_id,r.id,r.id,u.id,'published','answer'
 FROM core.reviews r,identity.users u WHERE r.id=$2 AND u.username=$3`, fmt.Sprintf("69000000%02d", n), root.ID, fmt.Sprintf("participant_%d", n))
			errors <- err
		}()
	}
	for range 12 {
		if err := <-errors; err != nil {
			t.Fatal(err)
		}
	}
	f.count(13, "SELECT count(DISTINCT seq) FROM core.review_thread_identities WHERE root_id=$1 AND seq BETWEEN 0 AND 12", root.ID)
	detail := decode[reviews.ReviewDetail](t, f.root.do("GET", "reviews/"+root.ShortCode, "", 200))
	if len(detail.Replies) != 12 {
		t.Fatal(len(detail.Replies))
	}
	for _, r := range detail.Replies {
		if !r.IsAnonymous || r.Author != nil || r.AnonymousSeq == nil || r.AnonymousLabel != reviews.FormatAnonymousHandle(*r.AnonymousSeq) || r.ParentAuthor == nil || !r.ParentAuthor.IsRootAuthor {
			t.Fatal(r.ThreadAuthor, r.ParentAuthor)
		}
	}
	query := "admin/reviews?school=east&root_id=" + root.ID + "&anonymous_seq=1"
	if page := decode[reviews.ReviewPage](t, f.root.do("GET", query, "", 200)); len(page.Items) != 1 || page.Items[0].AnonymousLabel != "Alice" {
		t.Fatal(page)
	}
	f.exec(`WITH extra AS(SELECT id FROM core.visible_courses WHERE school_id=$1 AND id<>$2 LIMIT 1),
 added AS(INSERT INTO core.reviews(short_code,school_id,kind,target_kind,target_id,term_id,author_id,state,body,enrollment_status,ratings)
 SELECT (6800000000+n)::text,r.school_id,'course','course',CASE WHEN n=100 THEN extra.id ELSE r.target_id END,r.term_id,u.id,'published','sample','enrolled',
 CASE WHEN n=100 THEN jsonb_set(r.ratings,'{recommendation}','3') ELSE r.ratings END
 FROM generate_series(1,100) n JOIN identity.users u ON u.username='participant_'||n,core.reviews r,extra WHERE r.id=$3 RETURNING id)
 INSERT INTO core.review_teachers(review_id,teacher_id) SELECT id,$4 FROM added`, root.SchoolID, root.TargetID, root.ID, root.TeacherIDs[0])
	summary := decode[reviews.ReviewSummary](t, f.member.do("GET", reviewList+"/summary?target_kind=teacher&target_id="+root.TeacherIDs[0], "", 200))
	if summary.RatedCount != 101 || summary.Averages.Recommendation != 4 || summary.Distribution.Recommendation != [5]int64{0, 0, 0, 0, 20} {
		t.Fatal(summary)
	}
	f.count(1, "SELECT count(*) FROM core.teacher_course_means WHERE teacher_id=$1 AND samples=101 AND mean=4", root.TeacherIDs[0])
}

func TestW3RatingPoliciesAndLabels(t *testing.T) {
	f := reviewClients(t)
	path := "admin/reviews/presentation/"
	const change = `{"rating_texts":{"en-US.quality.3":%q},"expected_revision":0,"reason":"test"}`
	f.root.do("PUT", path+"*", fmt.Sprintf(change, "Global"), 200)
	f.root.do("PUT", path+"east", fmt.Sprintf(change, "School"), 200)
	f.root.do("PUT", path+"east", fmt.Sprintf(change, "Stale"), 409)
	f.member.do("PUT", path+"east", fmt.Sprintf(change, "Denied"), 403)
	for school, want := range map[string]string{"east": "School", "west": "Global"} {
		p := decode[reviews.ReviewPresentation](t, f.member.do("GET", "schools/"+school+"/reviews/presentation", "", 200))
		if len(p.RatingTexts) != 240 || p.RatingTexts["en-US.quality.3"] != want || p.RatingTexts["ar-EG.workload.0"] == "" {
			t.Fatal(school, len(p.RatingTexts))
		}
	}
	for _, value := range []string{`{}`, `{"average_at":3,"recommended_at":3,"strongly_recommended_at":5,"min_reviews":3}`, `{"average_at":2,"recommended_at":3,"strongly_recommended_at":5,"min_reviews":1001}`} {
		f.root.do("PUT", "admin/policies/reviews.recommendation", `{"expected_revision":0,"value":`+value+`}`, 422)
	}
	f.recommendation("1000", 0)
}

func TestW3PolicyInheritance(t *testing.T) {
	f := reviewClients(t)
	f.root.do("PUT", "admin/policies/reviews.append", `{"school":"east","expected_revision":0,"value":{"cooldown_seconds":120}}`, 200)
	f.root.do("PUT", "admin/policies/reviews.append", `{"expected_revision":0,"value":{"max_per_review":9,"cooldown_seconds":600}}`, 200)
	f.root.do("PUT", "admin/policies/reviews.append", `{"expected_revision":1,"value":{"max_per_review":20}}`, 422)
	f.root.do("PUT", "admin/policies/reviews.append", `{"expected_revision":1,"value":{"extra":true}}`, 422)
	for school, seconds := range map[string]int{"east": 120, "west": 600} {
		rows := decode[[]struct {
			Key       string          `json:"key"`
			Effective json.RawMessage `json:"effective"`
		}](t, f.root.do("GET", "admin/policies?school="+school, "", 200))
		found := false
		for _, row := range rows {
			if row.Key != "reviews.append" {
				continue
			}
			found = true
			var value struct {
				Max      int `json:"max_per_review"`
				Cooldown int `json:"cooldown_seconds"`
			}
			if err := json.Unmarshal(row.Effective, &value); err != nil || value.Max != 9 || value.Cooldown != seconds {
				t.Fatal(school, value, err)
			}
		}
		if !found {
			t.Fatal("missing grouped policy", school)
		}
	}
}

func TestW3MixedAndClosedThreadAuthors(t *testing.T) {
	f := reviewClients(t)
	root := f.post()
	f.exec(`INSERT INTO identity.users(username,display_name) VALUES ('thread_test','Name for signed reply')`)
	f.exec(`INSERT INTO core.reviews(short_code,school_id,kind,target_kind,target_id,root_id,parent_id,author_id,state,body,signed)
 SELECT x.code,r.school_id,'reply',r.target_kind,r.target_id,r.id,r.id,u.id,'published',x.code,x.signed
 FROM core.reviews r CROSS JOIN identity.users u CROSS JOIN (VALUES ('6911111111',true),('6911111112',false)) x(code,signed)
 WHERE r.id=$1 AND u.username='thread_test'`, root.ID)
	path := "reviews/" + root.ShortCode
	get := func() map[string]reviews.Review {
		t.Helper()
		res := f.member.do("GET", path, "", 200)
		if strings.Contains(res.Body.String(), `"author_id"`) {
			t.Fatal("internal author id exposed")
		}
		out := map[string]reviews.Review{}
		for _, v := range decode[reviews.ReviewDetail](t, res).Replies {
			out[v.ShortCode] = v
		}
		return out
	}
	rows := get()
	signed, anon := rows["6911111111"], rows["6911111112"]
	if signed.Author == nil || signed.Author.Username != "thread_test" || signed.IsAnonymous || signed.AnonymousSeq != nil || signed.AnonymousLabel != "" ||
		anon.Author != nil || anon.AnonymousLabel != "Alice" {
		t.Fatal("mixed signed and anonymous attribution")
	}
	for _, p := range []reviews.Review{signed, anon} {
		reply := decode[reviews.Review](t, f.member.do("POST", path+"/replies", fmt.Sprintf(`{"parent_id":%q,"body":"reply from root"}`, p.ID), 200))
		if !reply.IsRootAuthor || !reply.IsAnonymous || reply.ParentAuthor == nil || reply.ParentAuthor.AnonymousLabel != p.AnonymousLabel ||
			(p.Signed && reply.ParentAuthor.DisplayName != "Name for signed reply") {
			t.Fatal(reply.ThreadAuthor, reply.ParentAuthor)
		}
	}
	f.exec(`UPDATE identity.users SET status='disabled' WHERE username='thread_test'`)
	rows = get()
	if len(rows) != 4 || rows[signed.ShortCode].Author != nil || rows[anon.ShortCode].AnonymousLabel != "Alice" {
		t.Fatal("unexpected identity after account closure")
	}
	for _, reply := range rows {
		if reply.ParentID == signed.ID && (reply.ParentAuthor == nil || reply.ParentAuthor.DisplayName != "") {
			t.Fatal("closed parent disclosed")
		}
	}
}
