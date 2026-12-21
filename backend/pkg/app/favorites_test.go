package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/community"
	"github.com/StuHelper/stuhelper/backend/internal/domains/favorites"
)

func TestFavoritesVisibilityFoldersAndBatch(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m, root := f.member, f.root
	folders := decode[favorites.FavoriteFolders](t, m.do("GET", "favorites/folders", "", 200)).Items
	if len(folders) != 1 || !folders[0].Default {
		t.Fatal(folders)
	}
	m.do("DELETE", "favorites/folders/"+folders[0].ID, "", 403)
	folder := decode[favorites.FavoriteFolder](t, m.do("POST", "favorites/folders", `{"name":"Cafe\u0301"}`, 200))
	if folder.Name != "Café" {
		t.Fatal(folder)
	}
	m.do("POST", "favorites/folders", `{"name":"Café"}`, 409)
	m.do("POST", "favorites/folders", `{"name":"123456789012345678901"}`, 422)
	m.do("PATCH", "favorites/folders/"+folder.ID, `{"name":"Stars","expected_revision":1}`, 200)
	p := decode[community.CommunityReceipt](t, m.do("POST", posts, square+"}", 200))
	bookmark := fmt.Sprintf(`{"target_kind":"post","target_id":%q,"folder_id":%q}`, p.ID, folder.ID)
	item := decode[favorites.FavoriteItem](t, m.do("POST", "favorites/targets/set", bookmark, 200))
	if !item.Available || item.Title != "Stargazing" || item.Folder != folder.ID {
		t.Fatal(item)
	}
	course := favorite(t, m, "course", f.course.ID)
	q := "favorites/items?kind=post&target_ids=" + p.ID + "," + course.Target
	list := decode[favorites.FavoritePage](t, m.do("GET", q, "", 200))
	if len(list.Items) != 1 || list.Items[0].ID != item.ID || !list.Items[0].Available {
		t.Fatal(list)
	}
	for _, sort := range []string{"name", "newest"} {
		url := "favorites/items?limit=1&sort=" + sort
		first := decode[favorites.FavoritePage](t, m.do("GET", url, "", 200))
		if len(first.Items) != 1 || first.Next == "" {
			t.Fatal(first)
		}
		last := decode[favorites.FavoritePage](t, m.do("GET", url+"&cursor="+first.Next, "", 200))
		if len(last.Items) != 1 || last.Items[0].ID == first.Items[0].ID || last.Next != "" {
			t.Fatal(last)
		}
		root.do("GET", url+"&cursor="+first.Next, "", 422)
	}
	m.do("POST", "favorites/items/batch-move", fmt.Sprintf(`{"item_ids":[%q,%q],"folder_id":%q}`, item.ID, course.ID, folder.ID), 200)
	m.do("DELETE", "favorites/folders/"+folder.ID, rev1, 409)
	m.do("DELETE", "favorites/folders/"+folder.ID, `{"expected_revision":2}`, 200)
	f.count(2, "SELECT count(*) FROM core.favorite_items WHERE folder_id=$1", folders[0].ID)
	m.do("POST", "favorites/items/batch-remove", fmt.Sprintf(`{"item_ids":[%q,%q]}`, item.ID, f.course.ID), 404)
	f.count(2, "SELECT count(*) FROM core.favorite_items WHERE folder_id=$1", folders[0].ID)
	refresh := "favorites/items/" + item.ID + "/refresh"
	for _, state := range []string{"hidden", "pending", "removed"} {
		f.exec("UPDATE core.community_posts SET state=$1,title='Unreleased title' WHERE id=$2", state, p.ID)
		got := decode[favorites.FavoriteItem](t, m.do("POST", refresh, "", 200))
		if got.Available || got.Title != "Stargazing" || got.Revision != 3 {
			t.Fatal(got)
		}
		if body := m.do("GET", q, "", 200).Body.String(); strings.Contains(body, "Unreleased") || !strings.Contains(body, `"available":false`) {
			t.Fatal(body)
		}
		root.do("POST", "favorites/targets/set", fmt.Sprintf(`{"target_kind":"post","target_id":%q}`, p.ID), 404)
	}
	f.exec("UPDATE core.community_posts SET state='published' WHERE id=$1", p.ID)
	got := decode[favorites.FavoriteItem](t, m.do("POST", refresh, "", 200))
	if !got.Available || got.Title != "Unreleased title" {
		t.Fatal(got)
	}
	m.do("POST", "favorites/items/batch-remove", fmt.Sprintf(`{"item_ids":[%q,%q]}`, item.ID, course.ID), 200)
	f.count(0, "SELECT count(*) FROM core.favorite_items")
}
func favorite(t *testing.T, c client, kind, id string) favorites.FavoriteItem {
	t.Helper()
	return decode[favorites.FavoriteItem](t, c.do("POST", "favorites/targets/set", fmt.Sprintf(`{"target_kind":%q,"target_id":%q}`, kind, id), 200))
}
func TestCommunityFavoriteCatalogMerge(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	root, m := f.root, f.member
	root.do("PUT", "admin/policies/community.default_moderation_mode", `{"school":"east","value":"pending","expected_revision":0}`, 200)
	const admin = "admin/schools/east/"
	course := decode[catalog.CourseItem](t, root.do("POST", admin+"courses", `{"name":"Canonical"}`, 200))
	teacher := decode[catalog.Teacher](t, root.do("POST", admin+"teachers", `{"name":"Canonical"}`, 200))
	for _, tc := range []struct{ kind, src, dst string }{{"course", f.course.ID, course.ID}, {"teacher", f.course.TeacherIDs[0], teacher.ID}} {
		favorite(t, m, tc.kind, tc.src)
		favorite(t, m, tc.kind, tc.dst)
		other := favorite(t, root, tc.kind, tc.src)
		p := decode[community.CommunityReceipt](t, m.do("POST", posts, square+fmt.Sprintf(`,"linked_kind":%q,"linked_id":%q,"campus_id":%q}`, tc.kind, tc.src, *f.course.CampusID), 200))
		root.do("POST", admin+tc.kind+"s/"+tc.src+"/merge", mergeBody(tc.dst, 1, 1), 200)
		f.count(2, "SELECT count(*) FROM core.favorite_items WHERE target_id=$1", tc.dst)
		f.count(1, "SELECT count(*) FROM core.favorite_items WHERE id=$1 AND target_id=$2 AND revision=2", other.ID, tc.dst)
		if x := favorite(t, m, tc.kind, tc.src); x.Target != tc.dst {
			t.Fatal(x)
		}
		f.count(1, `SELECT count(*) FROM core.community_posts p JOIN platform.moderation_tasks t ON t.target_id=p.id WHERE p.id=$1 AND linked_id=$2 AND p.revision=2 AND t.target_revision=2 AND t.campus_id IS NOT DISTINCT FROM p.campus_id`, p.ID, tc.dst)
		root.do("POST", decisionPath(p.Task), `{"action":"approve","expected_revision":2}`, 200)
	}
}
func TestFavoritesCapsAndOwnerIsolation(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m, root := f.member, f.root
	foreign := decode[favorites.FavoriteFolders](t, root.do("GET", "favorites/folders", "", 200)).Items[0]
	m.do("POST", "favorites/targets/set", fmt.Sprintf(`{"target_kind":"course","target_id":%q,"folder_id":%q}`, f.course.ID, foreign.ID), 404)
	m.do("GET", "favorites/items?target_ids="+f.course.ID, "", 422)
	m.do("GET", "favorites/items?kind=course&target_ids="+strings.Repeat(f.course.ID+",", 100)+f.course.ID, "", 422)
	item := favorite(t, m, "review", f.post().ID)
	m.do("POST", "favorites/targets/remove", fmt.Sprintf(`{"target_kind":"review","target_id":%q}`, item.Target), 200)
	f.exec(`INSERT INTO core.favorite_folders(owner_id,name) SELECT id,'group-'||n FROM identity.users CROSS JOIN generate_series(1,199) n WHERE username='member'`)
	m.do("POST", "favorites/folders", `{"name":"Over limit"}`, 409)
	page := decode[favorites.FavoriteFolders](t, m.do("GET", "favorites/folders", "", 200))
	if len(page.Items) != 100 || !page.Items[0].Default || page.Next == "" {
		t.Fatal(len(page.Items))
	}
	last := decode[favorites.FavoriteFolders](t, m.do("GET", "favorites/folders?cursor="+page.Next, "", 200))
	if len(last.Items) != 100 || last.Items[0].Default || last.Next != "" {
		t.Fatal(len(last.Items))
	}
	f.exec(`INSERT INTO core.favorite_items(owner_id,folder_id,target_kind,target_id,target_code,school_slug,title_snapshot)
 SELECT owner_id,id,'post',uuidv7(),'1111111111','east','Snapshot' FROM core.favorite_folders CROSS JOIN generate_series(1,10000) WHERE id=$1`, item.Folder)
	var batch string
	if err := f.owner.QueryRow(t.Context(), "SELECT string_agg(target_id::text,',') FROM (SELECT target_id FROM core.favorite_items WHERE folder_id=$1 ORDER BY id LIMIT 100) items", item.Folder).Scan(&batch); err != nil {
		t.Fatal(err)
	}
	query := "favorites/items?kind=post&target_ids=" + batch
	for _, tc := range []struct {
		filter string
		want   int
	}{{"", 30}, {"&limit=30", 30}, {"&limit=100", 100}} {
		page := decode[favorites.FavoritePage](t, m.do("GET", query+tc.filter, "", 200))
		if len(page.Items) != tc.want {
			t.Fatal(tc.filter, len(page.Items))
		}
	}
	m.do("POST", "favorites/targets/set", fmt.Sprintf(`{"target_kind":"course","target_id":%q}`, f.course.ID), 409)
}
