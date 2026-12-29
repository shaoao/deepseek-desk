package transport

import (
	"context"
	"strings"
	"testing"
)

func TestListLoginDevicesParses(t *testing.T) {
	var got string
	tr := attachScript(t, func(code string) (string, error) {
		got = code
		return `{"status":200,"code":0,"data":{"auth_tokens":[` +
			`{"token_id":"t-current","is_current":true,"label":{"style":"Primary","text":"Harness"},"client_platform":"web","device_name":"Mac","os":"macOS","created_at":1766383200},` +
			`{"token_id":"t-plain","is_current":false,"label":{"style":"secondary","text":""},"client_platform":"web","device_name":null,"os":"iOS","created_at":null},` +
			`{"token_id":"","is_current":false,"os":"ignored"},` +
			`{"token_id":"12345","is_current":false,"label":null,"client_platform":"app","device_name":"Pixel","os":"Android","created_at":1766380000.5}` +
			`]}}`, nil
	})
	list, err := tr.ListLoginDevices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("len = %d, want 3 (%+v)", len(list), list)
	}
	cur := list[0]
	if cur.TokenID != "t-current" || !cur.IsCurrent || cur.DeviceName != "Mac" || cur.OS != "macOS" || cur.CreatedAt != 1766383200 {
		t.Fatalf("current = %+v", cur)
	}
	if cur.Label == nil || cur.Label.Style != "primary" || cur.Label.Text != "Harness" {
		t.Fatalf("label = %+v", cur.Label)
	}
	plain := list[1]
	if plain.IsCurrent || plain.DeviceName != "" || plain.CreatedAt != 0 || plain.Label != nil {
		t.Fatalf("plain = %+v", plain)
	}
	last := list[2]
	if last.TokenID != "12345" || last.Label != nil || last.ClientPlatform != "app" || last.CreatedAt != 1766380000.5 {
		t.Fatalf("last = %+v", last)
	}
	if !strings.Contains(got, `/api/v0/users/auth_token/list`) {
		t.Fatalf("request = %s", got)
	}
}

func TestListLoginDevicesRejectsBusinessError(t *testing.T) {
	tr := attachScript(t, func(code string) (string, error) {
		return `{"status":200,"code":7,"data":{}}`, nil
	})
	if _, err := tr.ListLoginDevices(context.Background()); err == nil || KindOf(err) != ErrProtocol {
		t.Fatalf("err = %v, want protocol error", err)
	}
	tr = attachScript(t, func(code string) (string, error) {
		return `{"status":200,"code":40003,"data":{}}`, nil
	})
	if _, err := tr.ListLoginDevices(context.Background()); err == nil || KindOf(err) != ErrAuth {
		t.Fatalf("err = %v, want auth error", err)
	}
}

func TestRevokeLoginDeviceReturnsBizCode(t *testing.T) {
	cases := []struct {
		reply string
		want  int
	}{
		{`{"status":200,"code":0,"data":{}}`, 0},
		{`{"status":200,"code":1,"data":{}}`, 1},
		{`{"status":200,"code":2,"data":{}}`, 2},
		{`{"status":200,"code":5,"data":{}}`, 5},
	}
	var got string
	for _, tc := range cases {
		tr := attachScript(t, func(code string) (string, error) {
			got = code
			return tc.reply, nil
		})
		code, err := tr.RevokeLoginDevice(context.Background(), "tok-1")
		if err != nil {
			t.Fatal(err)
		}
		if code != tc.want {
			t.Fatalf("code = %d, want %d", code, tc.want)
		}
	}
	if !strings.Contains(got, `/api/v0/users/auth_token/revoke`) || !strings.Contains(got, `"token_id":"tok-1"`) {
		t.Fatalf("request = %s", got)
	}
}
