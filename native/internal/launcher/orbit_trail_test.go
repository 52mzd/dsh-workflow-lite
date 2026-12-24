//go:build windows || (darwin && !ios) || (linux && !android)

package launcher

import "testing"

func TestVisitStampsPerProject(t *testing.T) {
	project := func(key string, time int64) Project {
		p := reviewProject()
		p.Generation, p.Root = key, key
		p.Recent = append(append(p.Recent, p.Recent...), p.Recent...)
		for i := range p.Recent {
			p.RecentAt = append(p.RecentAt, time+int64(i))
		}
		return p
	}
	state := State{Projects: []Project{project("recent", 3000), project("earlier", 1000)}}
	for _, mode := range []string{preview, projectScene} {
		scene := sceneFor(state, mode, false)
		source, ok := scene.stamp(1, 11)
		if !ok || source.root != "earlier" || source.at != 1000 || len(scene.Trail) != 24 {
			t.Fatal(mode, source, scene.Trail)
		}
	}
}

func TestRimUsesVisitTimesAndOwnSector(t *testing.T) {
	p := reviewProject()
	p.Generation = "one"
	p.RecentAt = []int64{1000, 2000, 3000, 4000}
	state := State{Projects: []Project{{Root: "/no-data"}, p}, Selected: 1}
	for _, mode := range []string{projectScene, replay, preview} {
		scene := sceneFor(state, mode, false)
		if len(scene.Trail) != 4 || scene.Trail[0].Title != "2.2 审查" || scene.Trail[2].Title != scene.Trail[0].Title || scene.Trail[2].At == scene.Trail[0].At {
			t.Fatalf("lost a visit in %v: %+v", mode, scene.Trail)
		}
		want := 1
		if mode == replay {
			want = 2
		}
		if scene.Trail[1].Index != want {
			t.Fatal("repair attached to wrong sector")
		}
	}
	state.Projects[1].Generation = ""
	if len(sceneFor(state, projectScene, false).Trail) != 0 {
		t.Fatal("stale stamp after disconnect")
	}
}
