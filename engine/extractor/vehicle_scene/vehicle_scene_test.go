package vehicle_scene

import (
	"slices"
	"testing"

	"github.com/qmuntal/gltf"
)

func TestGuessSeats(t *testing.T) {
	seats := []Seat{{Name: "attach_driver"}, {Name: "attach_gunner"}, {Name: "attach_gunner_l"}}
	if got := guessSeats("enter_gunner", seats); !slices.Equal(got, []int{1}) {
		t.Fatalf("got seats %v", got)
	}
	doc := &gltf.Document{Nodes: []*gltf.Node{{Name: "attach_driver"}, {Name: "ATTACH_DRIVER"}}}
	if index, ok := findNode(doc, map[uint32]bool{1: true, 0: true}, seats[0]); !ok || index != 0 {
		t.Fatalf("got node %d, %v", index, ok)
	}
}

func TestCloneSubtree(t *testing.T) {
	doc := &gltf.Document{
		Nodes: []*gltf.Node{{Children: []uint32{1}, Skin: gltf.Index(0)}, {Name: "joint"}},
		Skins: []*gltf.Skin{{Joints: []uint32{1}, Skeleton: gltf.Index(0)}},
	}
	root, scope := cloneSubtree(doc, 0, map[uint32]bool{0: true})
	if root != 2 || !scope[3] || !slices.Equal(doc.Nodes[root].Children, []uint32{3}) {
		t.Fatalf("cloned root %d, scope %v", root, scope)
	}
	if *doc.Nodes[root].Skin != 1 || !slices.Equal(doc.Skins[1].Joints, []uint32{3}) {
		t.Fatalf("cloned skin did not refer to the cloned joint")
	}
	if *doc.Nodes[0].Skin != 0 || !slices.Equal(doc.Skins[0].Joints, []uint32{1}) {
		t.Fatal("cloning modified the original skin")
	}
}

func TestGuessSeatsWithSideAndRole(t *testing.T) {
	seats := []Seat{
		{Name: "attach_driver"}, {Name: "attach_gunner"},
		{Name: "attach_gunner_l"}, {Name: "attach_gunner_r"},
		{Name: "attach_passenger_right"},
	}
	for _, tc := range []struct {
		event string
		want  []int
	}{
		{"enter_front_left", []int{0}},
		{"enter_gunner_left", []int{2}},
		{"enter_gunner_right", []int{3}},
		{"enter_passenger_right", []int{4}},
		{"exit_pilot", nil},
	} {
		t.Run(tc.event, func(t *testing.T) {
			if got := guessSeats(tc.event, seats); !slices.Equal(got, tc.want) {
				t.Fatalf("got seats %v, want %v", got, tc.want)
			}
		})
	}
}
