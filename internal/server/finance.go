package server

import (
	"net/http"
	"time"

	"bridge-core/internal/model"
)

func (a *App) handleClientServicePeriods(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if _, _, ok := a.requireRootAdmin(w, r); !ok {
		return
	}
	month := r.URL.Query().Get("month")
	start, err := time.ParseInLocation("2006-01", month, model.BeijingLocation)
	if err != nil || start.Format("2006-01") != month || start.Year() < 1 {
		writeError(w, http.StatusBadRequest, "month must be YYYY-MM")
		return
	}
	periods, err := a.store.ListClientServicePeriods(start, start.AddDate(0, 1, 0))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, periods)
}
