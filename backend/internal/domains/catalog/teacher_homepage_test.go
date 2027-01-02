package catalog

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"github.com/StuHelper/stuhelper/backend/internal/academic"
	"html"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/testdb"
)

func TestRenderTeacherHomepageSectionContactMaskingAndHiding(t *testing.T) {
	t.Parallel()
	sections, err := json.Marshal([]appcore.TeacherHomepageSection{
		{Title: "联系方式", HTML: "<p>邮箱：sec-contact@faculty.example.edu，电话：010-82310001</p>"},
		{Title: "电子邮箱", HTML: "<p>only-email@faculty.example.edu</p>"},
		{Title: "办公地点", HTML: "<p>新主楼G510</p>"},
		{Title: "招生信息", HTML: "<p>欢迎发送简历至 recruit@faculty.example.edu 或致电 010-82318888。</p>"},
		{Title: "个人简介", HTML: "<p>长期从事形式化验证研究。</p>"},
	})
	if err != nil {
		t.Fatal(err)
	}
	profile := &sqlc.GetEffectiveTeacherHomepageProfileRow{
		Name:     "张教授",
		Sections: sections,
	}
	allowlist := loadedAllowlist{
		AllowedFields: []HomepageFieldSelector{
			{Field: "name"},
			{Field: "sections", Label: "联系方式"},
			{Field: "sections", Label: "电子邮箱"},
			{Field: "sections", Label: "办公地点"},
			{Field: "sections", Label: "招生信息"},
			{Field: "sections", Label: "个人简介"},
		},
		FieldsCustomized: true,
	}

	// Default masked state: sections containing contacts are masked and contacts_available=true.
	masked := renderTeacherHomepage("east", "1000000001", profile, nil, loadedControls{PageVisibility: "visible"}, allowlist, false)
	if masked.Profile == nil || !masked.ContactsAvailable {
		t.Fatalf("expected contacts_available=true for contact sections, got %+v", masked)
	}
	secByTitle := map[string]string{}
	for _, s := range masked.Profile.Sections {
		secByTitle[s.Title] = s.HTML
	}
	for _, title := range []string{"联系方式", "电子邮箱", "办公地点"} {
		if secByTitle[title] != homepageMaskedPlaceholder {
			t.Fatalf("expected section %q masked to %q, got %q", title, homepageMaskedPlaceholder, secByTitle[title])
		}
	}
	if strings.Contains(secByTitle["招生信息"], "recruit@faculty.example.edu") || strings.Contains(secByTitle["招生信息"], "010-82318888") {
		t.Fatalf("expected inline email/phone masked in section, got %q", secByTitle["招生信息"])
	}
	if !strings.Contains(secByTitle["招生信息"], homepageMaskedPlaceholder) || !strings.Contains(secByTitle["招生信息"], "欢迎发送简历至") {
		t.Fatalf("expected non-contact text preserved around mask, got %q", secByTitle["招生信息"])
	}
	if secByTitle["个人简介"] != "<p>长期从事形式化验证研究。</p>" {
		t.Fatalf("expected unrelated section untouched, got %q", secByTitle["个人简介"])
	}

	// Revealed state restores original HTML.
	revealed := renderTeacherHomepage("east", "1000000001", profile, nil, loadedControls{PageVisibility: "visible"}, allowlist, true)
	revByTitle := map[string]string{}
	for _, s := range revealed.Profile.Sections {
		revByTitle[s.Title] = s.HTML
	}
	if !strings.Contains(revByTitle["联系方式"], "sec-contact@faculty.example.edu") || !strings.Contains(revByTitle["招生信息"], "recruit@faculty.example.edu") {
		t.Fatalf("expected revealed contacts restored, got %+v", revByTitle)
	}

	// Hiding email/phone/office_location hides matching contact sections even when revealed.
	hiddenCtrl := loadedControls{
		PageVisibility: "visible",
		Rules: []HomepageFieldRule{
			{Field: HomepageFieldSelector{Field: "email"}, Hidden: true},
			{Field: HomepageFieldSelector{Field: "phone"}, Hidden: true},
			{Field: HomepageFieldSelector{Field: "office_location"}, Hidden: true},
		},
	}
	hidden := renderTeacherHomepage("east", "1000000001", profile, nil, hiddenCtrl, allowlist, true)
	for _, s := range hidden.Profile.Sections {
		if s.Title == "联系方式" || s.Title == "电子邮箱" || s.Title == "办公地点" {
			t.Fatalf("expected hidden contact section %q omitted, got %+v", s.Title, hidden.Profile.Sections)
		}
	}
}

func TestTickHomepageRefreshSchedulesMultiDayPerMonth(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	ext := &Extension{
		Recommendation: func(context.Context, *sqlc.Queries, string) (academic.Recommendation, error) {
			return academic.Recommendation{Minimum: 5, Average: 2.5, Recommended: 3.5, Strong: 4.5}, nil
		},
	}
	b := appcore.New(func(appcore.Config) []appcore.Extension { return []appcore.Extension{ext} })
	f := testdb.Open(t, b, appcore.Config{
		DevSeed:   true,
		Origins:   "http://localhost:5173",
		CursorKey: rand.Text() + rand.Text(),
	}, nil)
	if _, err := b.Build(f.Config, f.Runtime); err != nil {
		t.Fatal(err)
	}

	var schoolID string
	if err := f.Owner.QueryRow(ctx, `SELECT id::text FROM core.schools WHERE slug='east'`).Scan(&schoolID); err != nil {
		t.Fatal(err)
	}
	var siteID string
	if err := f.Owner.QueryRow(ctx, `
		INSERT INTO core.teacher_homepage_sites(
			school_id, code, name, base_url, adapter_key, enabled,
			schedule_enabled, schedule_days, schedule_start_minute, schedule_window_minutes,
			schedule_timezone, updated_at
		) VALUES (
			$1, 'multi-day', 'Multi Day Site', 'https://faculty.example.edu/people', 'faculty_v1', true,
			true, '{1,15}'::smallint[], 180, 60, 'Asia/Shanghai', '2026-03-01T00:00:00+08:00'::timestamptz
		) RETURNING id::text
	`, schoolID).Scan(&siteID); err != nil {
		t.Fatal(err)
	}

	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	countRuns := func() int {
		var n int
		if err := f.Owner.QueryRow(ctx, `SELECT count(*) FROM core.teacher_homepage_refresh_runs WHERE site_id=$1 AND trigger='scheduled'`, siteID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Day 1 inside window (03:05) -> creates run #1.
	day1Tick1 := time.Date(2026, 3, 1, 3, 5, 0, 0, loc)
	if err := ext.tickHomepageRefreshSchedules(ctx, f.Runtime, day1Tick1); err != nil {
		t.Fatal(err)
	}
	if n := countRuns(); n != 1 {
		t.Fatalf("expected 1 scheduled run on day 1, got %d", n)
	}
	// Align requested_at with simulated day 1 tick and mark succeeded so inflight unique index frees up.
	if _, err := f.Owner.Exec(ctx, `UPDATE core.teacher_homepage_refresh_runs SET requested_at=$1, status='succeeded', finished_at=$1 WHERE site_id=$2`, day1Tick1.UTC(), siteID); err != nil {
		t.Fatal(err)
	}

	// Day 1 second tick inside same window (03:20) -> deduplicated, still 1 run.
	day1Tick2 := time.Date(2026, 3, 1, 3, 20, 0, 0, loc)
	if err := ext.tickHomepageRefreshSchedules(ctx, f.Runtime, day1Tick2); err != nil {
		t.Fatal(err)
	}
	if n := countRuns(); n != 1 {
		t.Fatalf("expected deduplicated run within day 1 window, got %d", n)
	}

	// Day 15 inside window (03:05) of the SAME month -> must create run #2!
	day15Tick1 := time.Date(2026, 3, 15, 3, 5, 0, 0, loc)
	if err := ext.tickHomepageRefreshSchedules(ctx, f.Runtime, day15Tick1); err != nil {
		t.Fatal(err)
	}
	if n := countRuns(); n != 2 {
		t.Fatalf("expected 2nd scheduled run on day 15 of same month, got %d", n)
	}
	if _, err := f.Owner.Exec(ctx, `UPDATE core.teacher_homepage_refresh_runs SET requested_at=$1, status='succeeded', finished_at=$1 WHERE site_id=$2 AND status='queued'`, day15Tick1.UTC(), siteID); err != nil {
		t.Fatal(err)
	}

	// Day 15 second tick inside same window (03:25) -> deduplicated, still 2 runs.
	day15Tick2 := time.Date(2026, 3, 15, 3, 25, 0, 0, loc)
	if err := ext.tickHomepageRefreshSchedules(ctx, f.Runtime, day15Tick2); err != nil {
		t.Fatal(err)
	}
	if n := countRuns(); n != 2 {
		t.Fatalf("expected deduplicated run within day 15 window, got %d", n)
	}
}

func TestHomepageMixedContactVisibility(t *testing.T) {
	t.Parallel()
	profile := &sqlc.GetEffectiveTeacherHomepageProfileRow{
		Name:          "Instructor",
		ExtraFields:   []byte(`[{"label":"Department","value":"Lab 13812345678@faculty.example / 010-82310001"},{"label":"联系方式","value":"010-82310002/desk@faculty.example"}]`),
		Sections:      []byte(`[{"title":"联系方式","html":"<p>office&#64;faculty.example / <b>010-82310003</b></p>"}]`),
		BiographyHtml: `<p>电话/邮箱：<b>010-82310002</b>/<em>desk&#64;faculty.example</em> <a href="mailto:desk@faculty.example">邮件</a></p>`,
		ResearchHtml:  "<p>Lab 010&nbsp;8231&nbsp;0002</p>",
	}
	media := []sqlc.ListTeacherHomepageBodyAssetsRow{
		{Field: "biography", Title: "咨询电话 010-82310002", LinkUrl: "TeL:010-82310002"},
		{Field: "research", Title: "邮箱 desk@faculty.example", LinkUrl: "mAiLtO:desk@faculty.example"},
		{Field: "research", Title: "Guide", LinkUrl: "https://faculty.example/guide"},
		{Field: "research", Title: "Contact", LinkUrl: "https://faculty.example/contact?email=desk%40faculty.example"},
	}
	allow := loadedAllowlist{AllowedFields: defaultHomepageAllowedFields()}
	for _, tc := range []struct{ email, phone bool }{{true, false}, {false, true}, {false, false}, {true, true}} {
		ctrl := loadedControls{PageVisibility: "visible"}
		if !tc.email {
			ctrl.Rules = append(ctrl.Rules, HomepageFieldRule{Field: HomepageFieldSelector{Field: "email"}, Hidden: true})
		}
		if !tc.phone {
			ctrl.Rules = append(ctrl.Rules, HomepageFieldRule{Field: HomepageFieldSelector{Field: "phone"}, Hidden: true})
		}
		for _, reveal := range []bool{false, true} {
			got := renderTeacherHomepage("east", "1000000001", profile, media, ctrl, allow, reveal)
			if got.Profile == nil || got.ContactsAvailable != (tc.email || tc.phone) {
				t.Fatalf("%+v reveal=%t: %+v", tc, reveal, got)
			}
			p := got.Profile
			if strings.Contains(p.BiographyHTML, "desk@faculty.example") != (reveal && tc.email) {
				t.Fatalf("%+v reveal=%t bio=%s", tc, reveal, p.BiographyHTML)
			}
			if strings.Contains(p.BiographyHTML, "010-82310002") != (reveal && tc.phone) {
				t.Fatalf("%+v reveal=%t bio=%s", tc, reveal, p.BiographyHTML)
			}
			if strings.Contains(html.UnescapeString(p.ResearchHTML), "010\u00a08231\u00a00002") != (reveal && tc.phone) {
				t.Fatalf("%+v reveal=%t research=%s", tc, reveal, p.ResearchHTML)
			}
			if len(p.BodyMedia) != 4 {
				t.Fatalf("expected 4 media items, got %+v", p.BodyMedia)
			}
			wantLinks := []bool{reveal && tc.phone, reveal && tc.email, true, reveal && tc.email}
			for i, wantVisible := range wantLinks {
				wantURL := ""
				if wantVisible {
					wantURL = media[i].LinkUrl
				}
				if p.BodyMedia[i].LinkURL != wantURL {
					t.Fatalf("%+v reveal=%t item %d link=%q want=%q", tc, reveal, i, p.BodyMedia[i].LinkURL, wantURL)
				}
			}
		}
	}
}

func TestHomepageNumericURLsNotCleared(t *testing.T) {
	t.Parallel()
	const (
		sourceURL = "https://faculty.edu.cn/teachers/20230101"
		pdfURL    = "https://faculty.example.edu/archive/20260301/papers.pdf"
	)
	profile := &sqlc.GetEffectiveTeacherHomepageProfileRow{
		Name:          "李教授",
		SourceUrl:     sourceURL,
		ExtraFields:   []byte(`[{"label":"归档","value":"` + pdfURL + `"}]`),
		BiographyHtml: `<p>http://faculty.edu.cn/teachers/89765432 查看 <a href="` + pdfURL + `">20260301 论文归档</a> 与 <a href="` + sourceURL + `">官方主页</a></p>`,
	}
	media := []sqlc.ListTeacherHomepageBodyAssetsRow{
		{Field: "biography", Title: "课程大纲", LinkUrl: pdfURL},
	}
	allow := loadedAllowlist{AllowedFields: append(defaultHomepageAllowedFields(), HomepageFieldSelector{Field: "fields", Label: "归档"})}
	for _, hidePhone := range []bool{false, true} {
		ctrl := loadedControls{PageVisibility: "visible"}
		if hidePhone {
			ctrl.Rules = []HomepageFieldRule{{Field: HomepageFieldSelector{Field: "phone"}, Hidden: true}}
		}
		for _, reveal := range []bool{false, true} {
			got := renderTeacherHomepage("east", "1000000001", profile, media, ctrl, allow, reveal)
			if got.Profile == nil {
				t.Fatalf("hidePhone=%t reveal=%t: nil profile", hidePhone, reveal)
			}
			if got.ContactsAvailable {
				t.Fatalf("hidePhone=%t reveal=%t: numeric URLs falsely flagged contacts_available", hidePhone, reveal)
			}
			if got.Profile.SourceURL != sourceURL {
				t.Fatalf("hidePhone=%t reveal=%t: SourceURL=%q want=%q", hidePhone, reveal, got.Profile.SourceURL, sourceURL)
			}
			if len(got.Profile.BodyMedia) != 1 || got.Profile.BodyMedia[0].LinkURL != pdfURL {
				t.Fatalf("hidePhone=%t reveal=%t: BodyMedia=%+v want LinkURL=%q", hidePhone, reveal, got.Profile.BodyMedia, pdfURL)
			}
			if len(got.Profile.ExtraFields) != 1 || got.Profile.ExtraFields[0].Value != pdfURL {
				t.Fatalf("lost numeric URL in extra fields: %+v", got.Profile.ExtraFields)
			}
			if got.Profile.BiographyHTML != profile.BiographyHtml {
				t.Fatalf("hidePhone=%t reveal=%t: links stripped from BiographyHTML=%q", hidePhone, reveal, got.Profile.BiographyHTML)
			}
		}
	}
}

func TestHomepageDatesBesidePhones(t *testing.T) {
	t.Parallel()
	var contacts bool
	got := maskContactsText("20240229 归档，电话：20260301，https://faculty.edu/87654321,010-82310001，https://faculty.edu/20260301电话:010-82310002，20260230", nil, false, &contacts)
	if !contacts || got != "20240229 归档，电话：***，https://faculty.edu/87654321,***，https://faculty.edu/20260301电话:***，***" {
		t.Fatalf("unexpected masked text %q, contacts=%t", got, contacts)
	}
}
