package qq

import "testing"

func TestParseGroupAt(t *testing.T) {
	raw := []byte(`{
	  "id": "msg-1",
	  "content": "/help",
	  "group_openid": "group-1",
	  "author": {"id": "user-1", "member_openid": "member-1"}
	}`)
	ev, err := parseGroupAt(raw)
	if err != nil {
		t.Fatal(err)
	}
	if ev.ID != "msg-1" || ev.UserOpenID != "user-1" || ev.GroupOpenID != "group-1" || ev.Content != "/help" {
		t.Fatalf("%+v", ev)
	}
}

func TestFlexInt(t *testing.T) {
	var n flexInt
	if err := n.UnmarshalJSON([]byte(`"7200"`)); err != nil || n != 7200 {
		t.Fatalf("%d %v", n, err)
	}
	if err := n.UnmarshalJSON([]byte(`30`)); err != nil || n != 30 {
		t.Fatalf("%d %v", n, err)
	}
}
