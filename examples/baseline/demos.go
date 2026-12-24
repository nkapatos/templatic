package main

import (
	"fmt"
	"net/http"
	"sync/atomic"

	"github.com/nkapatos/templatic/live"
	"github.com/nkapatos/templatic/templ"
	"github.com/nkapatos/templatic/templc"

	"example.com/baseline/components"
)

func mountRows(mux *http.ServeMux, w *live.World) {
	var rowRevision atomic.Uint64
	rows := w.Region("table.rows", func() templ.Component {
		return components.RowsTable(rowRevision.Load()%2 != 0)
	})
	components.RedrawRows.Handle(w, func(*live.Session, struct{}) (any, error) {
		rowRevision.Add(1)
		return nil, w.Redraw(rows.Name())
	})
	mux.Handle("GET /rows", templc.Handler(components.RowsPage(rows)))
	mux.Handle("POST /rows", components.RedrawRows.Form(w, nil))
}

func mountHooks(mux *http.ServeMux, w *live.World) {
	var noteRevision atomic.Uint64
	note := w.Region("hooks.note", func() templ.Component {
		return components.HookNote(fmt.Sprintf("Server note %d", noteRevision.Load()))
	})
	components.RedrawHook.Handle(w, func(*live.Session, struct{}) (any, error) {
		noteRevision.Add(1)
		return nil, w.Redraw(note.Name())
	})
	mux.Handle("GET /hooks", templc.Handler(components.HooksPage(note)))
	mux.Handle("POST /hooks", components.RedrawHook.Form(w, nil))
}

func mountProps(mux *http.ServeMux, w *live.World) {
	var propsRevision atomic.Int64
	var propsToggles atomic.Uint64
	pulse := live.NewCell(w, "props.pulse", 7)
	detail := w.Region("props.detail", components.PropsDetail)
	panel := w.Region("props.panel", func() templ.Component {
		if propsToggles.Load()%2 != 0 {
			return templ.NopComponent
		}
		return components.ProjectedPanel(detail, int(propsRevision.Load()), pulse)
	})
	components.RedrawProps.Handle(w, func(*live.Session, struct{}) (any, error) {
		propsRevision.Add(1)
		return nil, w.Redraw(panel.Name())
	})
	components.AdvancePulse.Handle(w, func(*live.Session, struct{}) (any, error) {
		pulse.Update(func(v int) int { return v + 1 })
		return nil, nil
	})
	components.TogglePanel.Handle(w, func(*live.Session, struct{}) (any, error) {
		propsToggles.Add(1)
		return nil, w.Redraw(panel.Name())
	})
	mux.Handle("GET /props", templc.Handler(components.PropsPage(panel)))
	mux.Handle("POST /props", components.RedrawProps.Form(w, nil))
	mux.Handle("POST /props/pulse", components.AdvancePulse.Form(w, nil))
	mux.Handle("POST /props/toggle", components.TogglePanel.Form(w, nil))
}
