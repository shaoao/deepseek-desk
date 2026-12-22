package transport

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func attachScript(t *testing.T, reply func(code string) (string, error)) *BridgeTransport {
	t.Helper()
	tr := NewBridge()
	tr.Attach(func(ctx context.Context, code string) (any, error) {
		if strings.HasPrefix(code, "return (function") {
			return "ok", nil
		}
		return reply(code)
	})
	return tr
}

func TestTrainingAllowedReadsAndUpdatesSetting(t *testing.T) {
	var got string
	tr := attachScript(t, func(code string) (string, error) {
		got = code
		if strings.Contains(code, "/api/v0/users/settings") {
			return `{"status":200,"code":0,"data":{"training_allowed":true}}`, nil
		}
		if strings.Contains(code, "/api/v0/users/update_settings") {
			return `{"status":200,"code":0}`, nil
		}
		return "", fmt.Errorf("unexpected code: %s", code)
	})
	v, err := tr.TrainingAllowed(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !v || !strings.Contains(got, `/api/v0/users/settings`) {
		t.Fatalf("TrainingAllowed = %v, code = %s", v, got)
	}
	if err := tr.SetTrainingAllowed(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `/api/v0/users/update_settings`) || !strings.Contains(got, `"training_allowed":false`) {
		t.Fatalf("update request = %s", got)
	}
}

func TestListSharedLinksPaginatesAndParses(t *testing.T) {
	var got string
	tr := attachScript(t, func(code string) (string, error) {
		got = code
		return `{"status":200,"code":0,"data":{"shares":[` +
			`{"share_id":"s1","created_at":1766383200.5,"chat_session_id":"c1","hint":"第一条"},` +
			`{"share_id":123,"created_at":1766383100,"hint":"第二条"}]}}`, nil
	})
	list, err := tr.ListSharedLinks(context.Background(), 20, 1766383300.25)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ShareID != "s1" || list[0].Hint != "第一条" || list[0].ChatSessionID != "c1" {
		t.Fatalf("list = %+v", list)
	}
	if list[1].ShareID != "123" || list[1].CreatedAt != 1766383100 {
		t.Fatalf("second = %+v", list[1])
	}
	if !strings.Contains(got, `/api/v0/share/list?count=20`) ||
		!strings.Contains(got, `lte_date=1766383300.25`) {
		t.Fatalf("request = %s", got)
	}
	// First page omits lte_date.
	if _, err := tr.ListSharedLinks(context.Background(), 20, 0); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "lte_date") {
		t.Fatalf("first page should omit lte_date: %s", got)
	}
}

func TestDeleteSharedLinkReturnsBizCode(t *testing.T) {
	var got string
	tr := attachScript(t, func(code string) (string, error) {
		got = code
		return `{"status":200,"code":1,"data":{}}`, nil
	})
	code, err := tr.DeleteSharedLink(context.Background(), "abc")
	if err != nil {
		t.Fatal(err)
	}
	if code != 1 {
		t.Fatalf("code = %d, want 1 (SHARE_NOT_FOUND)", code)
	}
	if !strings.Contains(got, `/api/v0/share/delete`) || !strings.Contains(got, `"share_id":"abc"`) {
		t.Fatalf("request = %s", got)
	}
}

func TestExportStatusAndRequest(t *testing.T) {
	reply := `{"status":200,"code":1,"data":{}}`
	tr := attachScript(t, func(code string) (string, error) {
		return reply, nil
	})
	info, err := tr.ExportStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.Status != "EMPTY" {
		t.Fatalf("NO_TASK status = %q", info.Status)
	}
	reply = `{"status":200,"code":2,"data":{}}`
	if info, err = tr.ExportStatus(context.Background()); err != nil || info.Status != "EMPTY" {
		t.Fatalf("EXPIRED = %+v, %v", info, err)
	}
	reply = `{"status":200,"code":0,"data":{"status":"FINISHED","history_download_url":"https://dl/full.zip","legacy_history_download_url":"https://dl/legacy.zip","exported_at":1766383200,"expires_at":1766988000}}`
	info, err = tr.ExportStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.Status != "FINISHED" || info.DownloadURL != "https://dl/full.zip" || info.LegacyURL != "https://dl/legacy.zip" {
		t.Fatalf("info = %+v", info)
	}
	if info.ExportAt != 1766383200000 || info.ExpireAt != 1766988000000 {
		t.Fatalf("timestamps = %d %d", info.ExportAt, info.ExpireAt)
	}
	reply = `{"status":200,"code":0,"data":{"status":"INIT"}}`
	if info, err = tr.ExportStatus(context.Background()); err != nil || info.Status != "PENDING" {
		t.Fatalf("INIT = %+v, %v", info, err)
	}
	reply = `{"status":200,"code":1,"data":{}}`
	code, err := tr.RequestExport(context.Background())
	if err != nil || code != 1 {
		t.Fatalf("RequestExport = %d, %v", code, err)
	}
}

func TestDataAuthError(t *testing.T) {
	tr := attachScript(t, func(code string) (string, error) {
		return `{"status":200,"code":40002,"data":null}`, nil
	})
	if _, err := tr.TrainingAllowed(context.Background()); KindOf(err) != ErrAuth {
		t.Fatalf("err = %v, want ErrAuth", err)
	}
}
