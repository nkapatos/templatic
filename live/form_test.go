package live

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type day struct{ time.Time }

func (d *day) UnmarshalText(b []byte) error {
	t, err := time.Parse("2006-01-02", string(b))
	d.Time = t
	return err
}

type orderIn struct {
	Title  string   `json:"title"`
	Qty    int      `json:"qty"`
	Max    *int     `json:"max"`
	Price  float64  `json:"price"`
	Gift   bool     `json:"gift"`
	Tags   []string `json:"tag"`
	Sizes  []int    `json:"size"`
	Due    day      `json:"due"`
	Ignore string   `json:"-"`
}

func (in orderIn) Validate() error {
	var errs []error
	if strings.TrimSpace(in.Title) == "" {
		errs = append(errs, Invalid("title", "required"))
	}
	if in.Qty < 0 {
		errs = append(errs, Invalid("qty", "cannot be negative"))
	}
	return errors.Join(errs...)
}

func TestTypedCallStaysJSON(t *testing.T) {
	w := NewWorld()
	var got orderIn
	NewCommand[orderIn]("order.place").Handle(w, func(_ *Session, in orderIn) (any, error) { got = in; return nil, nil })
	ts := serveWorld(t, w)
	st := openStream(t, ts, "json-sid")
	defer st.Close()
	st.discardUntilReady(t)
	if resp := postCommand(t, ts, "json-sid", "order.place", jsontext.Value(`{"title":"x","qty":2}`)); resp.StatusCode != http.StatusNoContent || got.Qty != 2 {
		t.Fatalf("typed call: %d %+v", resp.StatusCode, got)
	}
	if e := errorBody(t, postCommand(t, ts, "json-sid", "order.place", jsontext.Value(`{"title":"x","qty":"2"}`))); e.Fields["qty"] == "" {
		t.Fatalf("%+v", e)
	}
	body := `{"sid":"json-sid","action":"order.place","args":{},"form":"qty=1"}`
	resp, err := http.Post(ts.URL+"/live/commands", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("args+form: %d", resp.StatusCode)
	}
}

func TestFormRefusesNonFormInput(t *testing.T) {
	type nested struct {
		Addr struct{ City string } `json:"addr"`
	}
	_, err := NewCommand[nested]("x.y").Decode(formReq(url.Values{"addr": {"z"}}))
	if err == nil || len(InputErrors(err)) != 0 || !strings.Contains(err.Error(), "not a form field") {
		t.Fatalf("%v", err)
	}
	type inner struct{ A string }
	type dup struct {
		A string
		inner
	}
	if _, err := NewCommand[dup]("x.z").Decode(formReq(url.Values{})); err == nil || !strings.Contains(err.Error(), `two fields named "A"`) {
		t.Fatalf("%v", err)
	}
}

func TestFormPromotesEmbedded(t *testing.T) {
	type base struct {
		ID string `json:"id"`
	}
	type in struct {
		base
		N int `json:"n"`
	}
	got, err := NewCommand[in]("x.e").Decode(formReq(url.Values{"id": {"7"}, "n": {"2"}}))
	if err != nil || got.ID != "7" || got.N != 2 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestFormListsEveryError(t *testing.T) {
	w := NewWorld()
	cmd := NewCommand[orderIn]("order.place")
	cmd.Handle(w, func(*Session, orderIn) (any, error) { return At("/"), nil })
	h := cmd.Form(w, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, formReq(url.Values{"qty": {"x"}}))
	body, _ := io.ReadAll(rec.Result().Body)
	if rec.Code != http.StatusBadRequest || !strings.Contains(string(body), "title: required") || !strings.Contains(string(body), "qty: must be a whole number") {
		t.Fatalf("%d %q", rec.Code, body)
	}
}

func TestFormPointerInput(t *testing.T) {
	type in struct {
		N int `json:"n"`
	}
	got, err := NewCommand[*in]("x.p").Decode(formReq(url.Values{"n": {"2"}}))
	if err != nil || got == nil || got.N != 2 {
		t.Fatalf("no-JS: %+v %v", got, err)
	}
	got, err = decodeInput[*in](formArgs(url.Values{}))
	if err != nil || got == nil {
		t.Fatalf("empty form: %+v %v", got, err)
	}
}

func TestFormBodyTooLarge(t *testing.T) {
	w := NewWorld()
	cmd := NewCommand[orderIn]("order.big")
	cmd.Handle(w, func(*Session, orderIn) (any, error) { return At("/"), nil })
	h := http.MaxBytesHandler(cmd.Form(w, nil), 64)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, formReq(url.Values{"title": {strings.Repeat("x", 200)}}))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("got %d, want 413", rec.Code)
	}
}

func TestCommandBodyTooLarge(t *testing.T) {
	w := NewWorld()
	rec := httptest.NewRecorder()
	body := `{"sid":"s","action":"a","args":"` + strings.Repeat("x", maxCommandBytes) + `"}`
	w.Commands().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("got %d, want 413", rec.Code)
	}
}

func TestDecodeFormMalformedBody(t *testing.T) {
	r := httptest.NewRequest("POST", "/x", strings.NewReader("title=%zz"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := NewCommand[orderIn]("x.m").Decode(r); len(InputErrors(err)) != 1 || InputErrors(err)[0].Message != "malformed form" {
		t.Fatalf("got %v", err)
	}
}

func TestJSONPointerInput(t *testing.T) {
	type in struct {
		N int `json:"n"`
	}
	for _, raw := range []string{"", "null"} {
		got, err := decodeInput[*in](jsonArgs(jsontext.Value(raw)))
		if err != nil || got == nil {
			t.Fatalf("args %q: %+v %v", raw, got, err)
		}
	}
}

func TestCommandBodyRejectsTrailingData(t *testing.T) {
	w := NewWorld()
	rec := httptest.NewRecorder()
	w.Commands().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"sid":"s","action":"a"}{}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", rec.Code)
	}
}

func TestJSONInputErrorFieldIsThePointerPath(t *testing.T) {
	type address struct {
		Zip int `json:"zip"`
	}
	type in struct {
		Count   int     `json:"count"`
		Address address `json:"address"`
	}
	for _, c := range []struct{ raw, field, msg string }{
		{`{"count":"x"}`, "count", "expected int"},
		{`{"address":{"zip":"x"}}`, "address.zip", "expected int"},
		{`{"count":`, "", "malformed input"},
	} {
		var v in
		ies := InputErrors(jsonArgs(jsontext.Value(c.raw)).Into(&v))
		if len(ies) != 1 || ies[0].Field != c.field || ies[0].Message != c.msg {
			t.Fatalf("%s: got %+v, want %q %q", c.raw, ies, c.field, c.msg)
		}
	}
}

func TestOneHandlerServesFormAndCommand(t *testing.T) {
	w := NewWorld()
	runs := 0
	cmd := NewCommand[tagIn]("note.tag")
	cmd.Handle(w, func(_ *Session, in tagIn) (any, error) {
		runs++
		return At("/tag/" + in.ID), nil
	})
	ts := serveWorld(t, w)
	st := openStream(t, ts, "both")
	defer st.Close()
	st.discardUntilReady(t)
	resp := postCommand(t, ts, "both", "note.tag", jsontext.Value(`{"id":"n1","tag":["a"]}`))
	if resp.StatusCode != http.StatusOK || runs != 1 {
		t.Fatalf("command path: %d runs %d", resp.StatusCode, runs)
	}
	rec := httptest.NewRecorder()
	cmd.Form(w, nil).ServeHTTP(rec, formReq(url.Values{"id": {"n1"}, "tag": {"a"}}))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/tag/n1" || runs != 2 {
		t.Fatalf("form path: %d %q runs %d", rec.Code, rec.Header().Get("Location"), runs)
	}
}

func TestFormJSRedirectAnswersTheRuntime(t *testing.T) {
	w := NewWorld()
	newTestSession(t, w, "redir")
	cmd := NewCommand[tagIn]("note.tag")
	cmd.Handle(w, func(_ *Session, in tagIn) (any, error) { return Redirect("/tag/" + in.ID), nil })
	rec := httptest.NewRecorder()
	cmd.Form(w, nil).ServeHTTP(rec, formReqJS("redir", "", url.Values{"id": {"n2"}}))
	body, _ := io.ReadAll(rec.Result().Body)
	if rec.Code != http.StatusOK || strings.TrimSpace(string(body)) != `{"redirect":"/tag/n2"}` {
		t.Fatalf("js redirect: %d %q", rec.Code, body)
	}
}

func TestFormWithoutHandlerIsNotFound(t *testing.T) {
	rec := httptest.NewRecorder()
	NewCommand[tagIn]("note.missing").Form(NewWorld(), nil).ServeHTTP(rec, formReq(url.Values{"id": {"n1"}}))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("got %d, want 404", rec.Code)
	}
}

func TestRuntimeFormAtCommandEndpoint(t *testing.T) {
	w := NewWorld()
	runs := 0
	cmd := NewCommand[tagIn]("note.tag")
	cmd.Handle(w, func(_ *Session, in tagIn) (any, error) {
		runs++
		if in.ID == "bad" {
			return nil, Invalid("id", "bad")
		}
		return At("/tag/" + in.ID), nil
	})
	ts := serveWorld(t, w)
	st := openStream(t, ts, "formsid")
	defer st.Close()
	st.discardUntilReady(t)
	post := func(vals url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/live/commands", strings.NewReader(vals.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set(SidHeader, "formsid")
		r.Header.Set(FormHeader, "1")
		r.Header.Set(FormActionHeader, "note.tag")
		rec := httptest.NewRecorder()
		w.Commands().ServeHTTP(rec, r)
		return rec
	}
	id := w.mintSubmit("formsid")
	vals := url.Values{"id": {"n1"}, "tag": {"a", "b"}, SubmitField: {id}}
	first := post(vals)
	body, _ := io.ReadAll(first.Result().Body)
	if first.Code != http.StatusOK || !strings.Contains(string(body), `"/tag/n1"`) || runs != 1 {
		t.Fatalf("first: %d %q runs %d", first.Code, body, runs)
	}
	repeat := post(vals)
	if repeat.Code != first.Code || runs != 1 {
		t.Fatalf("repeat: %d runs %d", repeat.Code, runs)
	}
	bad := post(url.Values{"id": {"bad"}})
	if bad.Code != http.StatusBadRequest || runs != 2 {
		t.Fatalf("refused: %d runs %d", bad.Code, runs)
	}
}

func TestHandleRequestSeesCommandAndFormRequests(t *testing.T) {
	w := NewWorld()
	cmd := NewCommand[tagIn]("note.req")
	var calls []string
	cmd.HandleRequest(w, func(r *http.Request, _ *Session, in tagIn) (any, error) {
		calls = append(calls, r.Header.Get("X-Probe")+"|"+r.PathValue("id")+"|"+in.ID)
		return nil, nil
	})
	ts := serveWorld(t, w)
	st := openStream(t, ts, "reqsid")
	defer st.Close()
	st.discardUntilReady(t)
	body := `{"sid":"reqsid","action":"note.req","args":{"id":"j1"}}`
	req, err := http.NewRequest("POST", ts.URL+"/live/commands", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Probe", "cmd")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("command status: %d", resp.StatusCode)
	}
	mux := http.NewServeMux()
	mux.Handle("POST /items/{id}", cmd.Form(w, nil))
	if len(calls) != 1 || calls[0] != "cmd||j1" {
		t.Fatalf("command call: %v", calls)
	}
	// Use the mux path so id is c1 and wins over the posted id.
	reqForm := httptest.NewRequest("POST", "/items/c1", strings.NewReader(url.Values{"id": {"nope"}, "tag": {"a"}}.Encode()))
	reqForm.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	reqForm.Header.Set("X-Probe", "form")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, reqForm)
	if rec.Code != http.StatusNoContent || len(calls) != 2 || calls[1] != "form|c1|c1" {
		t.Fatalf("form request: %d calls %v", rec.Code, calls)
	}
}

func TestHandleRequestCanReadAnUploadedFile(t *testing.T) {
	w := NewWorld()
	cmd := NewCommand[struct{}]("note.upload")
	var got string
	cmd.HandleRequest(w, func(r *http.Request, _ *Session, _ struct{}) (any, error) {
		f, _, err := r.FormFile("file")
		if err != nil {
			return nil, err
		}
		defer f.Close()
		b, err := io.ReadAll(f)
		got = string(b)
		return nil, err
	})
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "a.csv")
	_, _ = fw.Write([]byte("id,title\n1,x\n"))
	_ = mw.Close()
	r := httptest.NewRequest("POST", "/upload", &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	cmd.Form(w, nil).ServeHTTP(rec, r)
	if rec.Code != http.StatusNoContent || got != "id,title\n1,x\n" {
		t.Fatalf("upload: %d %q", rec.Code, got)
	}
}
