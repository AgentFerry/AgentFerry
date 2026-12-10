package gui

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"

	"github.com/agentferry/agentferry/engine/internal/magpieimport"
	"github.com/agentferry/agentferry/engine/internal/settings"
)

// Settings › Sync's From Magpie (the first launch after installing a
// desktop app used to offer it): bring the providers, gateway keys,
// settings, library and memory of a Magpie installation into AgentFerry's
// own folder. The work is magpieimport's; this is the window's view of it,
// with a preview before anything is written.

type magpieImportView struct {
	Found  bool   `json:"found"`
	Source string `json:"source,omitempty"` // the folder found or chosen
	Shown  string `json:"shown,omitempty"`  // the same, for the page (~ for home)
	Dest   string `json:"dest"`
	Error  string `json:"error,omitempty"`
}

type magpieImportItem struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Note   string `json:"note,omitempty"`
}

type magpieImportReport struct {
	Source   string             `json:"source"`
	Dest     string             `json:"dest"`
	DryRun   bool               `json:"dryRun,omitempty"`
	Backup   string             `json:"backup,omitempty"`
	Added    int                `json:"added"`
	Merged   int                `json:"merged"`
	Replaced int                `json:"replaced"`
	Kept     int                `json:"kept"`
	Skipped  int                `json:"skipped"`
	More     int                `json:"more,omitempty"` // items past the ones listed
	Items    []magpieImportItem `json:"items,omitempty"`
	Error    string             `json:"error,omitempty"`
}

// magpieImportMost is how many items a report lists; a folder with
// thousands of memories says the rest as a count.
const magpieImportMost = 200

func magpieImportViewOf(from string) magpieImportView {
	v := magpieImportView{Dest: tilde(settings.Dir())}
	src, err := magpieimport.Locate(from)
	if err != nil {
		// no Magpie folder is the normal case for a new user; only an
		// answer about a folder the user named is an error
		if from != "" || !errors.Is(err, fs.ErrNotExist) {
			v.Error = err.Error()
		}
		return v
	}
	if !magpieimport.LooksLikeMagpie(src) {
		v.Error = src + " doesn't look like a Magpie config folder"
		return v
	}
	v.Found, v.Source, v.Shown = true, src, tilde(src)
	return v
}

func magpieImportReportOf(rep magpieimport.Report) magpieImportReport {
	out := magpieImportReport{
		Source: tilde(rep.Source), Dest: tilde(rep.Dest), DryRun: rep.DryRun,
		Backup: tilde(rep.Backup),
		Added:  rep.Added(), Merged: rep.Merged(), Replaced: rep.Replaced(),
		Kept: rep.Kept(), Skipped: rep.Skipped(),
	}
	for i, it := range rep.Items {
		if i == magpieImportMost {
			out.More = len(rep.Items) - magpieImportMost
			break
		}
		out.Items = append(out.Items, magpieImportItem{it.Path, string(it.Action), it.Note})
	}
	return out
}

func magpieImportRoutes(mux *http.ServeMux, w Windows) {
	mux.HandleFunc("GET /api/import/magpie", func(rw http.ResponseWriter, r *http.Request) {
		writeJSON(rw, magpieImportViewOf(""))
	})
	mux.HandleFunc("POST /api/import/magpie/{action}", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			From    string `json:"from"`
			Replace bool   `json:"replace"`
			Plugins bool   `json:"plugins"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil && !errors.Is(err, io.EOF) {
			fail(rw, err)
			return
		}
		switch r.PathValue("action") {
		case "choose":
			dir, err := w.ChooseFolder("Choose Magpie's config folder")
			if err != nil {
				fail(rw, err)
				return
			}
			if dir == "" {
				writeJSON(rw, magpieImportViewOf(in.From)) // cancelled: as it was
				return
			}
			v := magpieImportViewOf(dir)
			if !v.Found && v.Error == "" {
				v.Error = dir + " doesn't look like a Magpie config folder"
			}
			writeJSON(rw, v)
			return
		case "preview", "run":
			v := magpieImportViewOf(in.From)
			if !v.Found {
				writeJSON(rw, magpieImportReport{Error: v.Error})
				return
			}
			rep, err := magpieimport.Run(v.Source, settings.Dir(), magpieimport.Options{
				DryRun:  r.PathValue("action") == "preview",
				Replace: in.Replace,
				Plugins: in.Plugins,
			})
			if err != nil {
				fail(rw, err)
				return
			}
			writeJSON(rw, magpieImportReportOf(rep))
			return
		default:
			http.NotFound(rw, r)
		}
	})
}
