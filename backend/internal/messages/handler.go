package messages

import (
	"io"
	"net/http"
	"strconv"
	"strings"

	"vamsilk-backend/internal/platform/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	userID, err := h.svc.UserID(r.Header.Get("Authorization"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	var withID int64
	if r.URL.Query().Has("with") {
		withID, err = strconv.ParseInt(r.URL.Query().Get("with"), 10, 64)
		if err != nil || withID < 1 {
			httpx.Error(w, http.StatusBadRequest, "Укажите id собеседника: ?with=2")
			return
		}
	}
	list, err := h.svc.List(r.Context(), userID, withID)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, list)
}

func (h *Handler) Send(w http.ResponseWriter, r *http.Request) {
	userID, err := h.svc.UserID(r.Header.Get("Authorization"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		h.sendPhoto(w, r, userID)
		return
	}
	var input struct {
		RecipientID int64  `json:"recipientId"`
		Text        string `json:"text"`
	}
	if !httpx.Decode(w, r, &input) {
		return
	}
	message, err := h.svc.Send(r.Context(), userID, input.RecipientID, input.Text)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, message)
}

func (h *Handler) sendPhoto(w http.ResponseWriter, r *http.Request, userID int64) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		httpx.Error(w, http.StatusBadRequest, "Не получилось прочитать фотографию.")
		return
	}
	recipientID, err := strconv.ParseInt(r.FormValue("recipientId"), 10, 64)
	if err != nil || recipientID < 1 {
		httpx.Error(w, http.StatusBadRequest, "Укажите, кому отправить фотографию.")
		return
	}
	file, _, err := r.FormFile("photo")
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "Прикрепите фотографию.")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 8<<20+1))
	if err != nil || len(data) > 8<<20 {
		httpx.Error(w, http.StatusBadRequest, "Можно отправить фотографию размером до 8 МБ.")
		return
	}
	message, err := h.svc.SendPhoto(r.Context(), userID, recipientID, r.FormValue("text"), data)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, message)
}

func (h *Handler) Media(w http.ResponseWriter, r *http.Request) {
	userID, err := h.svc.UserID(mediaAuth(r))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	path, err := h.svc.OpenImage(r.Context(), userID, r.PathValue("token"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, path)
}

// mediaAuth lets the chat image load the file directly. A plain image request
// cannot set an Authorization header, so the same token is also read from the cookie.
func mediaAuth(r *http.Request) string {
	if header := r.Header.Get("Authorization"); header != "" {
		return header
	}
	cookie, err := r.Cookie("vamsilk-token")
	if err != nil || cookie.Value == "" {
		return ""
	}
	return "Bearer " + cookie.Value
}
