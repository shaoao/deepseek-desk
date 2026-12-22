package appui

import (
	"encoding/json"
	"strings"
)

// draftState keeps the composer contents for one conversation. Switching away
// from a conversation saves its text and pending attachments; switching back
// restores them, including uploads that finished while it was in the
// background.
type draftState struct {
	Input       string
	Attachments []*attachment
}

type persistedDraft struct {
	Input       string            `json:"input"`
	Attachments []persistedAttach `json:"attachments,omitempty"`
}

type persistedAttach struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Mime    string `json:"mime"`
	Size    int64  `json:"size"`
	IsImage bool   `json:"is_image,omitempty"`
	Width   int    `json:"width,omitempty"`
	Height  int    `json:"height,omitempty"`
	FileID  string `json:"file_id"`
	Pasted  bool   `json:"pasted,omitempty"`
	TextLen int    `json:"text_len,omitempty"`
}

func draftKey(sessionID string) string {
	if sessionID == "" {
		return "new"
	}
	return sessionID
}

// syncDraftSession saves the outgoing conversation's composer and restores the
// incoming one. It runs at the start of the main conversation view.
func (a *App) syncDraftSession(sessionID string) {
	if !a.draftLoaded {
		a.draftLoaded = true
		a.draftSession = sessionID
		a.restoreDraft(sessionID)
		return
	}
	if a.draftSession == sessionID {
		return
	}
	a.saveDraft(a.draftSession)
	a.draftSession = sessionID
	a.restoreDraft(sessionID)
}

func (a *App) saveDraft(sessionID string) {
	if a.drafts == nil {
		a.drafts = map[string]*draftState{}
	}
	key := draftKey(sessionID)
	atts := append([]*attachment(nil), a.attachments...)
	if a.input == "" && len(atts) == 0 {
		delete(a.drafts, key)
	} else {
		a.drafts[key] = &draftState{Input: a.input, Attachments: atts}
	}
	// Persist text and uploaded attachment metadata across restarts. Pending
	// in-memory uploads keep their bytes in a.drafts and are not persisted.
	pd := persistedDraft{Input: a.input}
	for _, att := range atts {
		if att == nil || att.FileID == "" || att.Uploading {
			continue
		}
		pd.Attachments = append(pd.Attachments, persistedAttach{
			Key: att.Key, Name: att.Name, Mime: att.Mime, Size: att.Size,
			IsImage: att.IsImage, Width: att.Width, Height: att.Height, FileID: att.FileID,
			Pasted: att.Pasted, TextLen: att.TextLen,
		})
	}
	if a.store != nil {
		if pd.Input == "" && len(pd.Attachments) == 0 {
			_ = a.store.SetMeta("draft:"+key, "")
		} else if raw, err := json.Marshal(pd); err == nil {
			_ = a.store.SetMeta("draft:"+key, string(raw))
		}
	}
}

func (a *App) restoreDraft(sessionID string) {
	key := draftKey(sessionID)
	if st, ok := a.drafts[key]; ok {
		a.input = st.Input
		a.attachments = append([]*attachment(nil), st.Attachments...)
		return
	}
	a.input = ""
	a.attachments = nil
	if a.store == nil {
		return
	}
	raw := strings.TrimSpace(a.store.GetMeta("draft:" + key))
	if raw == "" {
		return
	}
	var pd persistedDraft
	if err := json.Unmarshal([]byte(raw), &pd); err != nil {
		return
	}
	a.input = pd.Input
	for _, pa := range pd.Attachments {
		if pa.FileID == "" {
			continue
		}
		a.attachSeq++
		k := "att-" + strconvItoa(a.attachSeq)
		a.attachments = append(a.attachments, &attachment{
			Key: k, Name: pa.Name, Mime: pa.Mime, Size: pa.Size,
			IsImage: pa.IsImage, Width: pa.Width, Height: pa.Height,
			FileID: pa.FileID, Pasted: pa.Pasted, TextLen: pa.TextLen,
		})
	}
}
