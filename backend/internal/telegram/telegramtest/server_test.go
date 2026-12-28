package telegramtest

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOrdersFromOutside(t *testing.T) {
	server := httptest.NewServer(New("1:token", ""))
	defer server.Close()
	for body, want := range map[string]int{
		`{"do":"messages","chat":7}`:           http.StatusOK,
		`{"do":"reset"}`:                       http.StatusNoContent,
		`{"do":"block","chat":7}`:              http.StatusNoContent,
		`{"do":"fail","times":2,"status":500}`: http.StatusNoContent,
		`{"do":"fail"}`:                        http.StatusBadRequest,
		`{"do":"press_start"}`:                 http.StatusBadRequest,
		`{"do":"press_start","chat":7}`:        http.StatusBadRequest,
		`{"do":"dance"}`:                       http.StatusBadRequest,
		`{"do":"reset","chats":7}`:             http.StatusBadRequest,
		`reset`:                                http.StatusBadRequest,
	} {
		answer, err := http.Post(server.URL+"/do", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		text, _ := io.ReadAll(answer.Body)
		answer.Body.Close()
		if answer.StatusCode != want {
			t.Errorf("%s: %d %s, want %d", body, answer.StatusCode, text, want)
		}
		if strings.Contains(body, "messages") && strings.TrimSpace(string(text)) != "[]" {
			t.Errorf("a chat without a message has %s", text)
		}
	}
	answer, err := http.Get(server.URL + "/do")
	if err != nil {
		t.Fatal(err)
	}
	defer answer.Body.Close()
	said, _ := io.ReadAll(answer.Body)
	if answer.StatusCode != http.StatusOK || strings.TrimSpace(string(said)) != `{"calls":[],"webhook":""}` {
		t.Errorf("GET /do: %d %s", answer.StatusCode, said)
	}
}
