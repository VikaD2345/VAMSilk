package auth

import (
	"crypto/subtle"
	"net/http"
	"strconv"

	"vamsilk-backend/internal/platform/httpx"
)

type Handler struct {
	svc      *Service
	internal string
}

func NewHandler(svc *Service, internalToken string) *Handler {
	return &Handler{svc: svc, internal: internalToken}
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Username    string `json:"username"`
		DisplayName string `json:"displayName"`
		Password    string `json:"password"`
	}
	if !httpx.Decode(w, r, &input) {
		return
	}
	user, token, err := h.svc.Register(r.Context(), input.Username, input.DisplayName, input.Password)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"user": user, "token": token})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !httpx.Decode(w, r, &input) {
		return
	}
	user, token, err := h.svc.Login(r.Context(), input.Username, input.Password)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"user": user, "token": token})
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	user, err := h.svc.Current(r.Context(), r.Header.Get("Authorization"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, user)
}

func (h *Handler) Users(w http.ResponseWriter, r *http.Request) {
	user, err := h.svc.Current(r.Context(), r.Header.Get("Authorization"))
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.svc.Touch(r.Context(), user.ID)
	list, err := h.svc.List(r.Context())
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, list)
}

// InternalUser is called by the messages service. It is not published through the gateway.
func (h *Handler) InternalUser(w http.ResponseWriter, r *http.Request) {
	if !secureEqual(r.Header.Get("X-Internal-Token"), h.internal) {
		httpx.Error(w, http.StatusUnauthorized, "Требуется вход.")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		httpx.Error(w, http.StatusBadRequest, "Некорректный id пользователя.")
		return
	}
	exists, err := h.svc.Exists(r.Context(), id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "Не удалось получить пользователей.")
		return
	}
	if !exists {
		httpx.Error(w, http.StatusNotFound, "Получатель не найден.")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]int64{"id": id})
}

func secureEqual(got, want string) bool {
	if want == "" || len(got) != len(want) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}
