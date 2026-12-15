package program

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/pharci/godnc/internal/helpers"
)

var codePattern = regexp.MustCompile(`^[A-ZА-ЯЁ0-9][A-ZА-ЯЁ0-9._-]{0,31}$`)
var reservedName = regexp.MustCompile(`^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])(\.|$)`)

func ValidCode(code string) bool {
	return codePattern.MatchString(code) && !reservedName.MatchString(code) &&
		!strings.Contains(code, "..") && !strings.HasSuffix(code, ".") && !strings.HasSuffix(code, ".NC")
}

func readCode(w http.ResponseWriter, r *http.Request) (string, bool) {
	code := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("code")))
	if code != "" && !ValidCode(code) {
		helpers.WriteError(w, http.StatusBadRequest, "Укажите код без .nc длиной до 32 символов. Начните с буквы или цифры. Не используйте системные имена, две точки подряд или точку в конце.")
		return "", false
	}
	return code, true
}

func programError(w http.ResponseWriter, err error) {
	var dbErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		helpers.WriteError(w, http.StatusNotFound, "Программа не найдена.")
	case errors.As(err, &dbErr) && dbErr.Code == "23505":
		helpers.WriteError(w, http.StatusConflict, "Этот код уже занят. Укажите другой код программы.")
	default:
		helpers.InternalError(w, "save program", "Не удалось сохранить программу.", err)
	}
}
